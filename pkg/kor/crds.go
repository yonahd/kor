package kor

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"

	apiextensionsv1 "k8s.io/apiextensions-api/pkg/apis/apiextensions/v1"
	apiextensionsclientset "k8s.io/apiextensions-api/pkg/client/clientset/clientset"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

//go:embed exceptions/crds/crds.json
var crdsConfig []byte

// hasInstances reports whether crd has any instance. Each of servedVersions returns all
// instances, so the first one that can be listed decides. If none can be listed, for
// example because kor is not allowed to, the CRD is assumed to be in use.
func hasInstances(ctx context.Context, dynamicClient dynamic.Interface, crd apiextensionsv1.CustomResourceDefinition, servedVersions []string) bool {
	var listErr error
	for _, version := range servedVersions {
		gvr := schema.GroupVersionResource{
			Group:    crd.Spec.Group,
			Version:  version,
			Resource: crd.Spec.Names.Plural,
		}
		instances, err := dynamicClient.Resource(gvr).List(ctx, metav1.ListOptions{Limit: 1})
		if err == nil {
			return len(instances.Items) > 0
		}
		if !isMissing(err) {
			listErr = err
		}
	}
	if listErr != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to list instances of CRD %s, assuming it is in use: %v\n", crd.Name, listErr)
		return true
	}
	return false
}

func processCrds(apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, filterOpts *filters.Options) ([]ResourceInfo, error) {
	var unusedCRDs []ResourceInfo

	crds, err := apiExtClient.ApiextensionsV1().CustomResourceDefinitions().List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	config, err := unmarshalConfig(crdsConfig)
	if err != nil {
		return nil, err
	}

	for _, crd := range crds.Items {
		// Skip resources with ownerReferences if the general flag is set
		if filterOpts.IgnoreOwnerReferences && len(crd.OwnerReferences) > 0 {
			continue
		}

		if pass, _ := filter.SetObject(&crd).Run(filterOpts); pass {
			continue
		}

		if CheckFinalizers(crd.Finalizers, crd.DeletionTimestamp) {
			unusedCRDs = append(unusedCRDs, ResourceInfo{Name: crd.Name, Reason: pendingDeletionReason})
			continue
		}

		if crd.Labels["kor/used"] == "false" {
			reason := "Marked with unused label"
			unusedCRDs = append(unusedCRDs, ResourceInfo{Name: crd.Name, Reason: reason})
			continue
		}

		exceptionFound, err := isResourceException(crd.Name, crd.Namespace, config.ExceptionCrds)
		if err != nil {
			return nil, err
		}

		if exceptionFound {
			continue
		}

		// Instead of finding just one served version, iterate over all served versions
		servedVersions := []string{}
		for _, v := range crd.Spec.Versions {
			if v.Served {
				servedVersions = append(servedVersions, v.Name)
			}
		}

		// Skip this CRD if no served versions are found
		if len(servedVersions) == 0 {
			continue
		}

		if !hasInstances(filterOpts.RequestContext(), dynamicClient, crd, servedVersions) {
			reason := "CRD has no instances"
			unusedCRDs = append(unusedCRDs, ResourceInfo{Name: crd.Name, Reason: reason})
		}
	}
	return unusedCRDs, nil
}

func GetUnusedCrds(filterOpts *filters.Options, apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, outputFormat string, opts common.Opts) (string, error) {
	resources := make(map[string]map[string][]ResourceInfo)
	diff, err := processCrds(apiExtClient, dynamicClient, filterOpts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to process crds: %v\n", err)
	}
	switch opts.GroupBy {
	case "namespace":
		resources[""] = make(map[string][]ResourceInfo)
		resources[""]["Crd"] = diff
	case "resource":
		appendResources(resources, "Crd", "", diff)
	}

	var outputBuffer bytes.Buffer
	var jsonResponse []byte
	switch outputFormat {
	case "table":
		outputBuffer = FormatOutput(resources, opts)
	case "json", "yaml":
		var err error
		if jsonResponse, err = json.MarshalIndent(resources, "", "  "); err != nil {
			return "", err
		}
	}

	unusedCRDs, err := unusedResourceFormatter(outputFormat, outputBuffer, opts, jsonResponse)
	if err != nil {
		fmt.Printf("err: %v\n", err)
	}

	return unusedCRDs, nil
}
