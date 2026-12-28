package resources

import (
	_ "embed"

	apiextensionsv1 "k8s.io/apiextensions-api/pkg/apis/apiextensions/v1"
	apiextensionsclientset "k8s.io/apiextensions-api/pkg/client/clientset/clientset"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
)

//go:embed exceptions/crds/crds.json
var crdsConfig []byte

func processCrds(apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, filterOpts *filters.Options) ([]core.ResourceInfo, error) {
	crds, err := apiExtClient.ApiextensionsV1().CustomResourceDefinitions().List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	config, err := core.UnmarshalConfig(crdsConfig)
	if err != nil {
		return nil, err
	}

	return core.FindUnused(crds.Items, core.CommonChecks{FilterOpts: filterOpts, Exceptions: config.ExceptionCrds}, func(crd *apiextensionsv1.CustomResourceDefinition) (string, bool, error) {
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

		for _, version := range servedVersions {
			gvr := schema.GroupVersionResource{
				Group:    crd.Spec.Group,
				Version:  version,
				Resource: crd.Spec.Names.Plural,
			}
			instances, err := dynamicClient.Resource(gvr).Namespace("").List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
			if err != nil {
				// If we get an error querying the resource, skip this version
				continue
			}
			if len(instances.Items) > 0 {
				return "", false, nil
			}
		}

		return "CRD has no instances", true, nil
	})
}

func GetUnusedCrds(_ *filters.Options, apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, outputFormat string, opts common.Opts) (string, error) {
	unused, err := processCrds(apiExtClient, dynamicClient, &filters.Options{})
	return core.FormatClusterScoped("Crd", unused, err, outputFormat, opts)
}
