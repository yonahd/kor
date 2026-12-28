package testutils

import (
	"testing"

	apiextensionsv1 "k8s.io/apiextensions-api/pkg/apis/apiextensions/v1"
	apiextensionsfake "k8s.io/apiextensions-api/pkg/client/clientset/clientset/fake"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
)

func CreateTestCRDs(t *testing.T) (*apiextensionsfake.Clientset, *dynamicfake.FakeDynamicClient) {
	// Create a CRD with a served version
	crdWithServedVersion := &apiextensionsv1.CustomResourceDefinition{
		ObjectMeta: metav1.ObjectMeta{
			Name: "testresources.example.com",
		},
		Spec: apiextensionsv1.CustomResourceDefinitionSpec{
			Group: "example.com",
			Scope: apiextensionsv1.ClusterScoped,
			Names: apiextensionsv1.CustomResourceDefinitionNames{
				Plural:   "testresources",
				Singular: "testresource",
				Kind:     "TestResource",
			},
			Versions: []apiextensionsv1.CustomResourceDefinitionVersion{
				{
					Name:    "v1alpha1",
					Served:  false, // This version is not served
					Storage: false,
				},
				{
					Name:    "v1",
					Served:  true, // This version is served
					Storage: true,
				},
			},
		},
	}

	// Create a CRD with no served version (this should be skipped)
	crdWithNoServedVersion := &apiextensionsv1.CustomResourceDefinition{
		ObjectMeta: metav1.ObjectMeta{
			Name: "noservedresources.example.com",
		},
		Spec: apiextensionsv1.CustomResourceDefinitionSpec{
			Group: "example.com",
			Scope: apiextensionsv1.ClusterScoped,
			Names: apiextensionsv1.CustomResourceDefinitionNames{
				Plural:   "noservedresources",
				Singular: "noservedresource",
				Kind:     "NoServedResource",
			},
			Versions: []apiextensionsv1.CustomResourceDefinitionVersion{
				{
					Name:    "v1",
					Served:  false,
					Storage: true,
				},
			},
		},
	}

	// Create a CRD with only the first version not served (testing version selection)
	crdWithFirstVersionNotServed := &apiextensionsv1.CustomResourceDefinition{
		ObjectMeta: metav1.ObjectMeta{
			Name: "multiresources.example.com",
		},
		Spec: apiextensionsv1.CustomResourceDefinitionSpec{
			Group: "example.com",
			Scope: apiextensionsv1.ClusterScoped,
			Names: apiextensionsv1.CustomResourceDefinitionNames{
				Plural:   "multiresources",
				Singular: "multiresource",
				Kind:     "MultiResource",
			},
			Versions: []apiextensionsv1.CustomResourceDefinitionVersion{
				{
					Name:    "v1alpha1",
					Served:  false,
					Storage: false,
				},
				{
					Name:    "v1beta1",
					Served:  true, // This should be selected
					Storage: false,
				},
				{
					Name:    "v1",
					Served:  true,
					Storage: true,
				},
			},
		},
	}

	apiExtClient := apiextensionsfake.NewClientset(
		crdWithServedVersion,
		crdWithNoServedVersion,
		crdWithFirstVersionNotServed,
	)

	// Create a fake dynamic client with custom list kinds
	scheme := runtime.NewScheme()
	gvrToListKind := map[schema.GroupVersionResource]string{
		{Group: "monitoring.coreos.com", Version: "v1", Resource: "servicemonitors"}: "ServiceMonitorList",
		{Group: "example.com", Version: "v1", Resource: "testresources"}:             "TestResourceList",
		{Group: "example.com", Version: "v1beta1", Resource: "multiresources"}:       "MultiResourceList",
		{Group: "example.com", Version: "v1", Resource: "multiresources"}:            "MultiResourceList",
	}
	dynamicClient := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme, gvrToListKind)

	return apiExtClient, dynamicClient
}
