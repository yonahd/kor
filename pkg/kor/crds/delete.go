package crds

import (
	"context"
	"fmt"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"

	"github.com/yonahd/kor/pkg/core"
)

// customResources maps the type names used in the results to the API resource of
// the custom resources kor can delete.
var customResources = map[string]schema.GroupVersionResource{
	serviceMonitorType: core.ServiceMonitorGVR,
}

// IsDeletable reports whether DeleteResource supports the type.
func IsDeletable(resourceType string) bool {
	_, ok := customResources[resourceType]
	return ok
}

// DeleteResource deletes the reported custom resources and returns the entries to
// show in their place.
func DeleteResource(ctx context.Context, diff []core.ResourceInfo, dynamicClient dynamic.Interface, namespace, resourceType string, noInteractive bool) ([]core.ResourceInfo, error) {
	gvr, ok := customResources[resourceType]
	if !ok {
		return diff, fmt.Errorf("resource type '%s' is not supported", resourceType)
	}
	client := dynamicObjectClient{dynamicClient.Resource(gvr).Namespace(namespace)}
	return core.DeleteObjects(ctx, diff, client, namespace, resourceType, noInteractive)
}

// dynamicObjectClient is the core.ObjectClient of custom resources.
type dynamicObjectClient struct {
	resource dynamic.ResourceInterface
}

func (c dynamicObjectClient) Get(ctx context.Context, name string) (metav1.Object, error) {
	object, err := c.resource.Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return nil, err
	}
	return object, nil
}

func (c dynamicObjectClient) Update(ctx context.Context, object metav1.Object) error {
	custom, ok := object.(*unstructured.Unstructured)
	if !ok {
		return fmt.Errorf("unexpected object type %T", object)
	}
	_, err := c.resource.Update(ctx, custom, metav1.UpdateOptions{})
	return err
}

func (c dynamicObjectClient) Delete(ctx context.Context, name string) error {
	return c.resource.Delete(ctx, name, metav1.DeleteOptions{})
}
