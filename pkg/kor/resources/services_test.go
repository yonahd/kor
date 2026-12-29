package kor

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/kubernetes/scheme"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

func createTestServices(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testNamespace, err)
	}

	endpoint1 := CreateTestEndpoint(testNamespace, "test-endpoint1", 0, AppLabels)
	_, err = clientset.DiscoveryV1().EndpointSlices(testNamespace).Create(context.TODO(), endpoint1, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating fake endpoint: %v", err)
	}

	endpoint2 := CreateTestEndpoint(testNamespace, "test-endpoint2", 1, AppLabels)
	_, err = clientset.DiscoveryV1().EndpointSlices(testNamespace).Create(context.TODO(), endpoint2, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake endpoint: %v", err)
	}

	endpoint3 := CreateTestEndpoint(testNamespace, "test-endpoint3", 1, UsedLabels)
	_, err = clientset.DiscoveryV1().EndpointSlices(testNamespace).Create(context.TODO(), endpoint3, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake endpoint: %v", err)
	}

	endpoint4 := CreateTestEndpoint(testNamespace, "test-endpoint4", 1, UnusedLabels)
	_, err = clientset.DiscoveryV1().EndpointSlices(testNamespace).Create(context.TODO(), endpoint4, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake endpoint: %v", err)
	}

	return clientset
}

func TestGetEndpointsWithoutSubsets(t *testing.T) {
	clientset := createTestServices(t)

	servicesWithoutEndpoints, err := processNamespaceServices(clientset, testNamespace, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	if len(servicesWithoutEndpoints) != 2 {
		t.Errorf("Expected 2 service without endpoint, got %d", len(servicesWithoutEndpoints))
	}

	if servicesWithoutEndpoints[0].Name != "test-endpoint1" || servicesWithoutEndpoints[1].Name != "test-endpoint4" {
		t.Errorf("Expected 'test-endpoint1' and 'test-endpoint4', got %s, %s", servicesWithoutEndpoints[0], servicesWithoutEndpoints[1])
	}
}

func TestGetUnusedServicesStructured(t *testing.T) {
	clientset := createTestServices(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedServices(&filters.Options{}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedServicesStructured: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		testNamespace: {
			"Service": {
				"test-endpoint1",
				"test-endpoint4",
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

func TestFilterOwnerReferencedServices(t *testing.T) {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testNamespace, err)
	}

	// Create two services - one owned by deployment, one standalone
	// Service owned by deployment
	ownedService := CreateTestService(testNamespace, "owned-service")
	// Add owner reference to deployment
	ownedService.OwnerReferences = []v1.OwnerReference{
		{
			Kind: "Deployment",
			Name: "test-deployment",
		},
	}

	// Standalone Service
	standaloneService := CreateTestService(testNamespace, "standalone-service")

	_, err = clientset.CoreV1().Services(testNamespace).Create(context.TODO(), ownedService, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake service: %v", err)
	}

	_, err = clientset.CoreV1().Services(testNamespace).Create(context.TODO(), standaloneService, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake service: %v", err)
	}

	// Create EndpointSlices for the services
	// EndpointSlice for owned service (with endpoints)
	ownedEndpointSlice := CreateTestEndpoint(testNamespace, "owned-service-endpoints", 1, AppLabels)
	ownedEndpointSlice.Labels["kubernetes.io/service-name"] = "owned-service"
	ownedEndpointSlice.OwnerReferences = []v1.OwnerReference{
		{
			Kind: "Deployment",
			Name: "test-deployment",
		},
	}

	// EndpointSlice for standalone service (with endpoints)
	standaloneEndpointSlice := CreateTestEndpoint(testNamespace, "standalone-service-endpoints", 1, AppLabels)
	standaloneEndpointSlice.Labels["kubernetes.io/service-name"] = "standalone-service"

	_, err = clientset.DiscoveryV1().EndpointSlices(testNamespace).Create(context.TODO(), ownedEndpointSlice, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake endpoint slice: %v", err)
	}

	_, err = clientset.DiscoveryV1().EndpointSlices(testNamespace).Create(context.TODO(), standaloneEndpointSlice, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake endpoint slice: %v", err)
	}

	// Test without filter - should return both
	filterOptsNoSkip := &filters.Options{IgnoreOwnerReferences: false}
	unusedWithoutFilter, err := processNamespaceServices(clientset, testNamespace, filterOptsNoSkip, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused services: %v", err)
	}

	if len(unusedWithoutFilter) != 0 {
		t.Errorf("Expected 0 unused Service objects without filter (both have endpoints), got %d", len(unusedWithoutFilter))
	}

	// Remove the EndpointSlices that have endpoints, so only empty ones are left and both services are unused
	for _, name := range []string{"owned-service-endpoints", "standalone-service-endpoints"} {
		if err := clientset.DiscoveryV1().EndpointSlices(testNamespace).Delete(context.TODO(), name, v1.DeleteOptions{}); err != nil {
			t.Fatalf("Error deleting fake endpoint slice: %v", err)
		}
	}

	// EndpointSlice for owned service (without endpoints)
	ownedEndpointSliceNoEndpoints := CreateTestEndpoint(testNamespace, "owned-service-endpoints-empty", 0, AppLabels)
	ownedEndpointSliceNoEndpoints.Labels["kubernetes.io/service-name"] = "owned-service"
	ownedEndpointSliceNoEndpoints.OwnerReferences = []v1.OwnerReference{
		{
			Kind: "Deployment",
			Name: "test-deployment",
		},
	}

	// EndpointSlice for standalone service (without endpoints)
	standaloneEndpointSliceNoEndpoints := CreateTestEndpoint(testNamespace, "standalone-service-endpoints-empty", 0, AppLabels)
	standaloneEndpointSliceNoEndpoints.Labels["kubernetes.io/service-name"] = "standalone-service"

	_, err = clientset.DiscoveryV1().EndpointSlices(testNamespace).Create(context.TODO(), ownedEndpointSliceNoEndpoints, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake endpoint slice: %v", err)
	}

	_, err = clientset.DiscoveryV1().EndpointSlices(testNamespace).Create(context.TODO(), standaloneEndpointSliceNoEndpoints, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake endpoint slice: %v", err)
	}

	// Test without filter - should return both
	unusedWithoutFilter2, err := processNamespaceServices(clientset, testNamespace, filterOptsNoSkip, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused services: %v", err)
	}

	if len(unusedWithoutFilter2) != 2 {
		t.Errorf("Expected 2 unused Service objects without filter, got %d", len(unusedWithoutFilter2))
	}

	// Test with filter - should return only standalone
	filterOptsWithSkip := &filters.Options{IgnoreOwnerReferences: true}
	unusedWithFilter, err := processNamespaceServices(clientset, testNamespace, filterOptsWithSkip, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused services: %v", err)
	}

	if len(unusedWithFilter) != 1 {
		t.Errorf("Expected 1 unused Service object with filter, got %d", len(unusedWithFilter))
	}

	if unusedWithFilter[0].Name != "standalone-service" {
		t.Errorf("Expected standalone-service to be unused, got %s", unusedWithFilter[0].Name)
	}
}

func createTestPendingDeletionService(name string, labels map[string]string) *corev1.Service {
	service := CreateTestService(testNamespace, name)
	service.Labels = labels
	service.Finalizers = []string{"example.com/finalizer"}
	service.DeletionTimestamp = &v1.Time{Time: time.Now()}
	return service
}

func createTestServiceEndpoints(t *testing.T, clientset *fake.Clientset, serviceName string, endpointCount int) {
	t.Helper()
	endpoint := CreateTestEndpoint(testNamespace, serviceName+"-slice", endpointCount, map[string]string{})
	endpoint.Labels["kubernetes.io/service-name"] = serviceName
	if _, err := clientset.DiscoveryV1().EndpointSlices(testNamespace).Create(context.TODO(), endpoint, v1.CreateOptions{}); err != nil {
		t.Fatalf("Error creating fake endpoint slice: %v", err)
	}
}

func createTestServiceObject(t *testing.T, clientset *fake.Clientset, service *corev1.Service) {
	t.Helper()
	if _, err := clientset.CoreV1().Services(testNamespace).Create(context.TODO(), service, v1.CreateOptions{}); err != nil {
		t.Fatalf("Error creating fake service: %v", err)
	}
}

func TestProcessNamespaceServicesPendingDeletion(t *testing.T) {
	stuckInfo := func(name string) ResourceInfo {
		return ResourceInfo{Name: name, Reason: pendingDeletionReason}
	}

	tests := []struct {
		name       string
		filterOpts *filters.Options
		setup      func(t *testing.T, clientset *fake.Clientset)
		expected   []ResourceInfo
	}{
		{
			name:       "stuck service with endpoints is reported with the finalizer reason",
			filterOpts: &filters.Options{},
			setup: func(t *testing.T, clientset *fake.Clientset) {
				createTestServiceObject(t, clientset, createTestPendingDeletionService("stuck-svc", map[string]string{}))
				createTestServiceEndpoints(t, clientset, "stuck-svc", 1)
			},
			expected: []ResourceInfo{stuckInfo("stuck-svc")},
		},
		{
			name:       "stuck service without an endpointslice object is reported",
			filterOpts: &filters.Options{},
			setup: func(t *testing.T, clientset *fake.Clientset) {
				createTestServiceObject(t, clientset, createTestPendingDeletionService("stuck-svc", map[string]string{}))
			},
			expected: []ResourceInfo{stuckInfo("stuck-svc")},
		},
		{
			name:       "stuck service without endpoints is reported once",
			filterOpts: &filters.Options{},
			setup: func(t *testing.T, clientset *fake.Clientset) {
				createTestServiceObject(t, clientset, createTestPendingDeletionService("stuck-svc", map[string]string{}))
				createTestServiceEndpoints(t, clientset, "stuck-svc", 0)
			},
			expected: []ResourceInfo{stuckInfo("stuck-svc")},
		},
		{
			name:       "stuck service marked unused is reported once with the finalizer reason",
			filterOpts: &filters.Options{},
			setup: func(t *testing.T, clientset *fake.Clientset) {
				createTestServiceObject(t, clientset, createTestPendingDeletionService("stuck-svc", map[string]string{"kor/used": "false"}))
				createTestServiceEndpoints(t, clientset, "stuck-svc", 1)
			},
			expected: []ResourceInfo{stuckInfo("stuck-svc")},
		},
		{
			name:       "service with a deletion timestamp but no finalizers is not reported as stuck",
			filterOpts: &filters.Options{},
			setup: func(t *testing.T, clientset *fake.Clientset) {
				service := createTestPendingDeletionService("svc", map[string]string{})
				service.Finalizers = nil
				createTestServiceObject(t, clientset, service)
				createTestServiceEndpoints(t, clientset, "svc", 1)
			},
			expected: nil,
		},
		{
			name:       "unused service keeps its reason next to a stuck one",
			filterOpts: &filters.Options{},
			setup: func(t *testing.T, clientset *fake.Clientset) {
				createTestServiceObject(t, clientset, createTestPendingDeletionService("stuck-svc", map[string]string{}))
				createTestServiceEndpoints(t, clientset, "stuck-svc", 0)
				createTestServiceObject(t, clientset, CreateTestService(testNamespace, "empty-svc"))
				createTestServiceEndpoints(t, clientset, "empty-svc", 0)
				createTestServiceObject(t, clientset, CreateTestService(testNamespace, "used-svc"))
				createTestServiceEndpoints(t, clientset, "used-svc", 1)
			},
			expected: []ResourceInfo{stuckInfo("stuck-svc"), {Name: "empty-svc", Reason: "Service has no endpointslices"}},
		},
		{
			name:       "owner references are skipped when ignoring them",
			filterOpts: &filters.Options{IgnoreOwnerReferences: true},
			setup: func(t *testing.T, clientset *fake.Clientset) {
				service := createTestPendingDeletionService("stuck-svc", map[string]string{})
				service.OwnerReferences = []v1.OwnerReference{{Kind: "Deployment", Name: "test-deployment"}}
				createTestServiceObject(t, clientset, service)
				createTestServiceEndpoints(t, clientset, "stuck-svc", 1)
			},
			expected: nil,
		},
		{
			name:       "kor/used=true is skipped",
			filterOpts: &filters.Options{},
			setup: func(t *testing.T, clientset *fake.Clientset) {
				createTestServiceObject(t, clientset, createTestPendingDeletionService("stuck-svc", map[string]string{"kor/used": "true"}))
				createTestServiceEndpoints(t, clientset, "stuck-svc", 1)
			},
			expected: nil,
		},
		{
			name:       "excluded labels are skipped",
			filterOpts: &filters.Options{ExcludeLabels: []string{"team=a"}},
			setup: func(t *testing.T, clientset *fake.Clientset) {
				createTestServiceObject(t, clientset, createTestPendingDeletionService("stuck-svc", map[string]string{"team": "a"}))
				createTestServiceObject(t, clientset, createTestPendingDeletionService("other-svc", map[string]string{"team": "b"}))
			},
			expected: []ResourceInfo{stuckInfo("other-svc")},
		},
		{
			name:       "only included labels are listed",
			filterOpts: &filters.Options{IncludeLabels: "team=a"},
			setup: func(t *testing.T, clientset *fake.Clientset) {
				createTestServiceObject(t, clientset, createTestPendingDeletionService("stuck-svc", map[string]string{"team": "a"}))
				createTestServiceObject(t, clientset, createTestPendingDeletionService("other-svc", map[string]string{"team": "b"}))
			},
			expected: []ResourceInfo{stuckInfo("stuck-svc")},
		},
		{
			name:       "services newer than the age filter allows are skipped",
			filterOpts: &filters.Options{OlderThan: "1h"},
			setup: func(t *testing.T, clientset *fake.Clientset) {
				service := createTestPendingDeletionService("stuck-svc", map[string]string{})
				service.CreationTimestamp = v1.Time{Time: time.Now()}
				createTestServiceObject(t, clientset, service)
				createTestServiceEndpoints(t, clientset, "stuck-svc", 1)
			},
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clientset := fake.NewClientset()
			tt.setup(t, clientset)

			result, err := processNamespaceServices(clientset, testNamespace, tt.filterOpts, common.Opts{})
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}

			if !slices.Equal(result, tt.expected) {
				t.Errorf("Expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestServiceExceptionsMatchServiceName(t *testing.T) {
	clientset := fake.NewClientset()

	endpointSlices := []struct {
		namespace string
		service   string
	}{
		{"kube-system", "vpa-recommender"},
		{"gmp-system", "alertmanager"},
		{"gmp-system", "frontend"},
		{"openshift-monitoring", "prometheus"},
	}
	for _, s := range endpointSlices {
		slice := CreateTestEndpoint(s.namespace, s.service, 0, map[string]string{})
		slice.Name = s.service + "-abcde"
		_, err := clientset.DiscoveryV1().EndpointSlices(s.namespace).Create(context.TODO(), slice, v1.CreateOptions{})
		if err != nil {
			t.Fatalf("Error creating fake endpoint slice: %v", err)
		}
	}

	tests := []struct {
		namespace string
		expected  []string
	}{
		{"kube-system", nil},
		{"gmp-system", []string{"frontend"}},
		{"openshift-monitoring", nil},
	}
	for _, tt := range tests {
		unused, err := processNamespaceServices(clientset, tt.namespace, &filters.Options{}, common.Opts{})
		if err != nil {
			t.Fatalf("Error retrieving unused services: %v", err)
		}

		var names []string
		for _, r := range unused {
			names = append(names, r.Name)
		}
		if !reflect.DeepEqual(names, tt.expected) {
			t.Errorf("Namespace %s: expected unused services %v, got %v", tt.namespace, tt.expected, names)
		}
	}
}

func TestServiceExceptionsSkipPendingDeletion(t *testing.T) {
	clientset := fake.NewClientset()

	for _, name := range []string{"vpa-recommender", "stuck-svc"} {
		service := createTestPendingDeletionService(name, map[string]string{})
		service.Namespace = "kube-system"
		if _, err := clientset.CoreV1().Services("kube-system").Create(context.TODO(), service, v1.CreateOptions{}); err != nil {
			t.Fatalf("Error creating fake service: %v", err)
		}
	}

	unused, err := processNamespaceServices(clientset, "kube-system", &filters.Options{}, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused services: %v", err)
	}

	expected := []ResourceInfo{{Name: "stuck-svc", Reason: pendingDeletionReason}}
	if !slices.Equal(unused, expected) {
		t.Errorf("Expected %v, got %v", expected, unused)
	}
}

func TestEndpointSlicesWithoutServiceNameAreSkipped(t *testing.T) {
	clientset := fake.NewClientset()

	for name, labels := range map[string]map[string]string{
		"orphan-slice":        {},
		"orphan-slice-unused": {"kor/used": "false"},
	} {
		slice := CreateTestEndpoint(testNamespace, name, 0, map[string]string{})
		slice.Labels = labels
		if _, err := clientset.DiscoveryV1().EndpointSlices(testNamespace).Create(context.TODO(), slice, v1.CreateOptions{}); err != nil {
			t.Fatalf("Error creating fake endpoint slice: %v", err)
		}
	}

	unused, err := processNamespaceServices(clientset, testNamespace, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused services: %v", err)
	}

	if len(unused) != 0 {
		t.Errorf("Expected no unused services, got %v", unused)
	}
}

func TestServicesWithSeveralEndpointSlices(t *testing.T) {
	// The EndpointSlice controller makes one slice per IP family, sets the Service as its owner,
	// and keeps an empty slice for a family that no Pod has an address in.
	addSlice := func(t *testing.T, clientset *fake.Clientset, service, suffix string, endpointCount int, labels map[string]string) {
		t.Helper()
		slice := CreateTestEndpoint(testNamespace, service, endpointCount, labels)
		slice.Name = service + "-" + suffix
		slice.OwnerReferences = []v1.OwnerReference{{APIVersion: "v1", Kind: "Service", Name: service}}
		if _, err := clientset.DiscoveryV1().EndpointSlices(testNamespace).Create(context.TODO(), slice, v1.CreateOptions{}); err != nil {
			t.Fatalf("Error creating fake endpoint slice: %v", err)
		}
	}

	clientset := fake.NewClientset()
	for _, name := range []string{"empty-svc", "ipv4-only-svc", "marked-svc", "owned-svc"} {
		service := CreateTestService(testNamespace, name)
		if name == "owned-svc" {
			service.OwnerReferences = []v1.OwnerReference{{Kind: "Deployment", Name: "test-deployment"}}
		}
		createTestServiceObject(t, clientset, service)
	}
	addSlice(t, clientset, "empty-svc", "ipv4", 0, map[string]string{})
	addSlice(t, clientset, "empty-svc", "ipv6", 0, map[string]string{})
	addSlice(t, clientset, "ipv4-only-svc", "ipv4", 1, map[string]string{})
	addSlice(t, clientset, "ipv4-only-svc", "ipv6", 0, map[string]string{})
	addSlice(t, clientset, "marked-svc", "ipv4", 1, map[string]string{"kor/used": "false"})
	addSlice(t, clientset, "marked-svc", "ipv6", 0, map[string]string{"kor/used": "false"})
	addSlice(t, clientset, "owned-svc", "ipv4", 0, map[string]string{})

	empty := ResourceInfo{Name: "empty-svc", Reason: "Service has no endpointslices"}
	marked := ResourceInfo{Name: "marked-svc", Reason: "Marked with unused label"}
	owned := ResourceInfo{Name: "owned-svc", Reason: "Service has no endpointslices"}

	tests := []struct {
		name       string
		filterOpts *filters.Options
		expected   []ResourceInfo
	}{
		{"each unused service is reported once", &filters.Options{}, []ResourceInfo{empty, marked, owned}},
		{"only the owner of the service counts when ignoring owned resources", &filters.Options{IgnoreOwnerReferences: true}, []ResourceInfo{empty, marked}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			unused, err := processNamespaceServices(clientset, testNamespace, tt.filterOpts, common.Opts{})
			if err != nil {
				t.Fatalf("Error retrieving unused services: %v", err)
			}

			if !slices.Equal(unused, tt.expected) {
				t.Errorf("Expected %v, got %v", tt.expected, unused)
			}
		})
	}
}

func init() {
	scheme.Scheme = runtime.NewScheme()
	_ = appsv1.AddToScheme(scheme.Scheme)
}
