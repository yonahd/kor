package kor

import (
	"context"
	_ "embed"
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
	"github.com/yonahd/kor/pkg/kinds"
)

//go:embed exceptions/crds/crds.json
var crdsConfig []byte

// hasInstances reports whether CRD has any instance. Each of servedVersions returns all
// instances, so the first one that can be listed decides. If none can be listed, for
// example because kor is not allowed to, the CRD is assumed to be in use.
func hasInstances(ctx context.Context, dynamicClient dynamic.Interface, crd *apiextensionsv1.CustomResourceDefinition, servedVersions []string) bool {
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

func processCRDs(apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, filterOpts *filters.Options) ([]ResourceInfo, error) {
	crds, err := apiExtClient.ApiextensionsV1().CustomResourceDefinitions().List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	config, err := unmarshalConfig(crdsConfig)
	if err != nil {
		return nil, err
	}

	return findUnused(crds.Items, commonChecks{filterOpts: filterOpts, exceptions: config.ExceptionCRDs}, func(crd *apiextensionsv1.CustomResourceDefinition) (string, bool, error) {
		// Instead of finding just one served version, iterate over all served versions
		servedVersions := []string{}
		for _, v := range crd.Spec.Versions {
			if v.Served {
				servedVersions = append(servedVersions, v.Name)
			}
		}

		// Skip this CRD if no served versions are found
		if len(servedVersions) == 0 {
			return "", false, nil
		}

		if hasInstances(filterOpts.RequestContext(), dynamicClient, crd, servedVersions) {
			return "", false, nil
		}
		return "CRD has no instances", true, nil
	})
}

func GetUnusedCRDs(filterOpts *filters.Options, apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, outputFormat string, opts common.Opts) (string, error) {
	unused, err := processCRDs(apiExtClient, dynamicClient, filterOpts)
	return formatClusterScoped(kinds.CustomResourceDefinition, unused, err, outputFormat, opts)
}
