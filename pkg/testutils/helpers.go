package testutils

import (
	"context"
	"slices"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	fake "k8s.io/client-go/kubernetes/fake"
)

const StuckResourceVersion = "42"

// stuckMeta returns object metadata of a resource that is stuck in deletion on finalizers.
func StuckMeta(namespace, name string) metav1.ObjectMeta {
	return metav1.ObjectMeta{
		Name:              name,
		Namespace:         namespace,
		ResourceVersion:   StuckResourceVersion,
		UID:               types.UID("uid-" + name),
		Finalizers:        []string{"example.com/finalizer"},
		DeletionTimestamp: &metav1.Time{Time: time.Now()},
	}
}

func ActionVerbs(clientset *fake.Clientset) []string {
	var verbs []string
	for _, action := range clientset.Actions() {
		if action.GetVerb() != "get" {
			verbs = append(verbs, action.GetVerb())
		}
	}
	return verbs
}

func HasVerb(clientset *fake.Clientset, verb string) bool {
	for _, action := range clientset.Actions() {
		if action.GetVerb() == verb {
			return true
		}
	}
	return false
}

func CreateTestPendingDeletionService(name string, labels map[string]string) *corev1.Service {
	service := CreateTestService(TestNamespace, name)
	service.Labels = labels
	service.Finalizers = []string{"example.com/finalizer"}
	service.DeletionTimestamp = &metav1.Time{Time: time.Now()}
	return service
}

func CreateTestServiceEndpoints(t *testing.T, clientset *fake.Clientset, serviceName string, endpointCount int) {
	t.Helper()
	endpoint := CreateTestEndpoint(TestNamespace, serviceName+"-slice", endpointCount, map[string]string{})
	endpoint.Labels["kubernetes.io/service-name"] = serviceName
	if _, err := clientset.DiscoveryV1().EndpointSlices(TestNamespace).Create(context.TODO(), endpoint, metav1.CreateOptions{}); err != nil {
		t.Fatalf("Error creating fake endpoint slice: %v", err)
	}
}

// StringSlicesEqual reports whether a and b hold the same strings in any order.
func StringSlicesEqual(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}
