package kor

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/kubernetes/scheme"
	clienttesting "k8s.io/client-go/testing"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

func createTestIngresses(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testNamespace, err)
	}

	service1 := CreateTestService(testNamespace, "my-service-1")

	_, err = clientset.CoreV1().Services(testNamespace).Create(context.TODO(), service1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Service", err)
	}

	ingress1 := CreateTestIngress(testNamespace, "test-ingress-1", "my-service-1", "test-secret", AppLabels)
	_, err = clientset.NetworkingV1().Ingresses(testNamespace).Create(context.TODO(), ingress1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Ingress", err)
	}

	ingress2 := CreateTestIngress(testNamespace, "test-ingress-2", "my-service-2", "test-secret", AppLabels)
	_, err = clientset.NetworkingV1().Ingresses(testNamespace).Create(context.TODO(), ingress2, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Ingress", err)
	}

	ingress3 := CreateTestIngress(testNamespace, "test-ingress-3", "my-service-2", "test-secret", UsedLabels)
	_, err = clientset.NetworkingV1().Ingresses(testNamespace).Create(context.TODO(), ingress3, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Ingress", err)
	}

	ingress4 := CreateTestIngress(testNamespace, "test-ingress-4", "my-service-1", "test-secret", UnusedLabels)
	_, err = clientset.NetworkingV1().Ingresses(testNamespace).Create(context.TODO(), ingress4, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Ingress", err)
	}

	return clientset
}

func createTestIngressesWithOwnerReferences(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testNamespace, err)
	}

	// Ingress with ownerReferences (should be ignored when --ignore-owner-references is true)
	ingressWithOwner := CreateTestIngress(testNamespace, "test-ingress-with-owner", "non-existing-service", "test-secret", AppLabels)
	ingressWithOwner.OwnerReferences = []v1.OwnerReference{
		{
			APIVersion: "networking.k8s.io/v1",
			Kind:       "IngressClass",
			Name:       "test-ingress-class",
			UID:        "test-uid",
		},
	}
	_, err = clientset.NetworkingV1().Ingresses(testNamespace).Create(context.TODO(), ingressWithOwner, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake Ingress with ownerReferences: %v", err)
	}

	// Ingress without ownerReferences (should be included)
	ingressWithoutOwner := CreateTestIngress(testNamespace, "test-ingress-without-owner", "non-existing-service", "test-secret", AppLabels)
	_, err = clientset.NetworkingV1().Ingresses(testNamespace).Create(context.TODO(), ingressWithoutOwner, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake Ingress without ownerReferences: %v", err)
	}

	return clientset
}

func TestRetrieveUsedIngress(t *testing.T) {
	clientset := createTestIngresses(t)

	usedIngresses, err := retrieveUsedIngress(clientset, testNamespace, &filters.Options{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	if len(usedIngresses) != 2 {
		t.Errorf("Expected 2 used Ingress objects, got %d", len(usedIngresses))
	}

	if !contains(usedIngresses, "test-ingress-1") {
		t.Error("Expected specific Ingress objects in the list")
	}
}

func TestProcessNamespaceIngressesWithValidDefaultBackend(t *testing.T) {
	service := CreateTestService(testNamespace, "default-service")
	service.Spec.Ports = []corev1.ServicePort{{Port: 80}}
	ingress := CreateTestIngress(testNamespace, "test-ingress", "missing-service", "test-secret", AppLabels)
	path := &ingress.Spec.Rules[0].HTTP.Paths[0]
	pathType := networkingv1.PathTypePrefix
	path.PathType = &pathType
	path.Backend.Service.Port.Number = 80
	ingress.Spec.DefaultBackend = path.Backend.DeepCopy()
	ingress.Spec.DefaultBackend.Service.Name = service.Name
	clientset := fake.NewClientset(service, ingress)

	unused, err := processNamespaceIngresses(clientset, testNamespace, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Fatal(err)
	}
	if len(unused) != 0 {
		t.Fatalf("Ingress with an existing default backend was reported unused: %+v", unused)
	}
}

func TestProcessNamespaceIngressesServiceLookupError(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantUnused int
	}{
		{name: "not found", err: apierrors.NewNotFound(corev1.Resource("services"), "missing-service"), wantUnused: 1},
		{name: "forbidden", err: apierrors.NewForbidden(corev1.Resource("services"), "missing-service", errors.New("not allowed")), wantUnused: 0},
		{name: "server error", err: apierrors.NewInternalError(errors.New("etcd timeout")), wantUnused: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ingress := CreateTestIngress(testNamespace, "test-ingress", "missing-service", "test-secret", AppLabels)
			clientset := fake.NewClientset(ingress)
			clientset.PrependReactor("get", "services", func(clienttesting.Action) (bool, runtime.Object, error) {
				return true, nil, tt.err
			})

			unused, err := processNamespaceIngresses(clientset, testNamespace, &filters.Options{}, common.Opts{})
			if err != nil {
				t.Fatal(err)
			}
			if len(unused) != tt.wantUnused {
				t.Errorf("Expected %d unused Ingresses, got %+v", tt.wantUnused, unused)
			}
		})
	}
}

func TestProcessNamespaceIngressesWithOwnerReferences(t *testing.T) {
	clientset := createTestIngressesWithOwnerReferences(t)

	// Test with --ignore-owner-references=false (default behavior)
	unusedIngresses, err := processNamespaceIngresses(clientset, testNamespace, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	// Should include both Ingresses (with and without ownerReferences)
	if len(unusedIngresses) != 2 {
		t.Errorf("Expected 2 unused Ingresses, got %d", len(unusedIngresses))
	}

	// Test with --ignore-owner-references=true
	unusedIngresses, err = processNamespaceIngresses(clientset, testNamespace, &filters.Options{IgnoreOwnerReferences: true}, common.Opts{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	// Should only include Ingress without ownerReferences
	if len(unusedIngresses) != 1 {
		t.Errorf("Expected 1 unused Ingress when ignoring ownerReferences, got %d", len(unusedIngresses))
	}

	if unusedIngresses[0].Name != "test-ingress-without-owner" {
		t.Errorf("Expected 'test-ingress-without-owner', got %s", unusedIngresses[0].Name)
	}
}

func TestGetUnusedIngressesStructured(t *testing.T) {
	clientset := createTestIngresses(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedIngresses(&filters.Options{}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedIngressesStructured: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		testNamespace: {
			"Ingress": {
				"test-ingress-2",
				"test-ingress-4",
			},
		},
	}

	var actualOutput map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actualOutput); err != nil {
		t.Fatalf("Error unmarshaling actual output: %v", err)
	}

	if !reflect.DeepEqual(expectedOutput, actualOutput) {
		t.Errorf("Expected output does not match actual output")
	}
}

func TestGetUnusedIngressesStructuredWithOwnerReferences(t *testing.T) {
	clientset := createTestIngressesWithOwnerReferences(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	// Test with --ignore-owner-references=true
	output, err := GetUnusedIngresses(&filters.Options{IgnoreOwnerReferences: true}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedIngressesStructured: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		testNamespace: {
			"Ingress": {
				"test-ingress-without-owner",
			},
		},
	}

	var actualOutput map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actualOutput); err != nil {
		t.Fatalf("Error unmarshaling actual output: %v", err)
	}

	if !reflect.DeepEqual(expectedOutput, actualOutput) {
		t.Errorf("Expected output does not match actual output")
	}
}

func init() {
	scheme.Scheme = runtime.NewScheme()
	_ = appsv1.AddToScheme(scheme.Scheme)
}
