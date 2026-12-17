package kor

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apiextensionsfake "k8s.io/apiextensions-apiserver/pkg/client/clientset/clientset/fake"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	fakedynamic "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/rest"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

func TestCheckFinalizers(t *testing.T) {
	tests := []struct {
		name              string
		finalizers        []string
		deletionTimestamp *metav1.Time
		expectedResult    bool
	}{
		{"EmptyFinalizersAndNilDeletionTimestamp", []string{}, nil, false},
		{"NonEmptyFinalizersAndNilDeletionTimestamp", []string{"finalizer1", "finalizer2"}, nil, false},
		{"EmptyFinalizersAndDeletionTimestamp", []string{}, &metav1.Time{}, false},
		{"NonEmptyFinalizersAndDeletionTimestamp", []string{"finalizer1", "finalizer2"}, &metav1.Time{}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := CheckFinalizers(tt.finalizers, tt.deletionTimestamp)
			if result != tt.expectedResult {
				t.Errorf("Expected result %v, but got %v", tt.expectedResult, result)
			}
		})
	}
}

func TestRetrievePendingDeletionResources(t *testing.T) {
	scheme := runtime.NewScheme()

	gvr := schema.GroupVersionResource{Group: "testgroup", Version: "v1", Resource: "testresources"}
	testResource := CreateTestUnstructered("TestResource", gvr.GroupVersion().String(), testNamespace, "test-resource")
	testResource.SetFinalizers([]string{"test", "test2"})
	testResource.SetDeletionTimestamp(&metav1.Time{Time: time.Now()})
	dynamicClient := fakedynamic.NewSimpleDynamicClient(scheme, testResource)

	apiResourceLists := []*metav1.APIResourceList{
		{
			GroupVersion: "testgroup/v1",
			APIResources: []metav1.APIResource{
				{
					Name:         "testresources",
					Kind:         "TestResource",
					Verbs:        []string{"list"},
					Namespaced:   true,
					Group:        "testgroup",
					Version:      "v1",
					SingularName: "testresource",
				},
				{
					Name:         "testresourceswithoutlist",
					Kind:         "TestResourceWithoutList",
					Verbs:        []string{"get"},
					Namespaced:   true,
					Group:        "testgroup",
					Version:      "v1",
					SingularName: "testresourcewithoutlist",
				},
			},
		},
		{
			GroupVersion: "bad//api/version",
			APIResources: []metav1.APIResource{},
		},
	}

	tests := []struct {
		name             string
		apiResourceLists []*metav1.APIResourceList
		expectedError    bool
		expectedResult   []string
	}{
		{"resourceInTerminatingState", []*metav1.APIResourceList{apiResourceLists[0]}, false, []string{testResource.GetName()}},
		{"badGVList", []*metav1.APIResourceList{apiResourceLists[1]}, true, []string{}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := retrievePendingDeletionResources(test.apiResourceLists, dynamicClient, &filters.Options{})
			if (err != nil) != test.expectedError {
				t.Errorf("Expected error: %v, Got: %v", test.expectedError, err)
			}
			if deletedResources, ok := result[testNamespace][gvr.GroupVersion().WithResource("testresources")]; ok {
				deletedResourceNames := extractNames(deletedResources)
				if !slices.Equal(deletedResourceNames, test.expectedResult) {
					t.Errorf("Expected result: %v, Got: %v", test.expectedResult, deletedResources)
				}
			}
		})
	}
}

func extractNames(resources []ResourceInfo) []string {
	names := make([]string, len(resources))
	for i, resource := range resources {
		names[i] = resource.Name
	}
	return names
}

func TestGetResourcesWithFinalizersPendingDeletion(t *testing.T) {
	clientset := fake.NewClientset()
	dynamicClient := fakedynamic.NewSimpleDynamicClient(runtime.NewScheme())

	result, err := getResourcesWithFinalizersPendingDeletion(clientset, dynamicClient, &filters.Options{})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if len(result) != 0 {
		t.Errorf("Expected no pending deletion resources, got %v", result)
	}
}

func TestGetUnusedfinalizers(t *testing.T) {
	clientset := fake.NewClientset()
	dynamicClient, err := dynamic.NewForConfig(&rest.Config{Host: "http://localhost:1"})
	if err != nil {
		t.Fatalf("Error creating dynamic client: %v", err)
	}

	opts := common.Opts{GroupBy: "namespace"}
	output, err := GetUnusedfinalizers(&filters.Options{}, clientset, dynamicClient, "json", opts)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	var actual map[string]map[string][]ResourceInfo
	if err := json.Unmarshal([]byte(output), &actual); err != nil {
		t.Fatalf("Error unmarshaling output: %v", err)
	}
	if len(actual) != 0 {
		t.Errorf("Expected no pending deletion resources, got %v", actual)
	}
}

func TestProcessReportsResourcesPendingDeletion(t *testing.T) {
	namespaced := func(process func(kubernetes.Interface, string, *filters.Options, common.Opts) ([]ResourceInfo, error)) func(runtime.Object) ([]ResourceInfo, error) {
		return func(obj runtime.Object) ([]ResourceInfo, error) {
			return process(fake.NewClientset(obj), testNamespace, &filters.Options{}, common.Opts{})
		}
	}
	clusterScoped := func(process func(kubernetes.Interface, *filters.Options) ([]ResourceInfo, error)) func(runtime.Object) ([]ResourceInfo, error) {
		return func(obj runtime.Object) ([]ResourceInfo, error) {
			return process(fake.NewClientset(obj), &filters.Options{})
		}
	}

	tests := []struct {
		name    string
		object  metav1.Object
		process func(runtime.Object) ([]ResourceInfo, error)
	}{
		{"ClusterRoleBinding", CreateTestClusterRoleBinding(testNamespace, "test-crb", "test-sa"), func(obj runtime.Object) ([]ResourceInfo, error) {
			return processClusterRoleBindings(fake.NewClientset(obj), &filters.Options{}, common.Opts{})
		}},
		{"ClusterRole", CreateTestClusterRole("test-cluster-role", AppLabels), clusterScoped(processClusterRoles)},
		{"ConfigMap", CreateTestConfigmap(testNamespace, "test-configmap", AppLabels), namespaced(processNamespaceCM)},
		{"CRD", &apiextensionsv1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "testresources.example.com"}}, func(obj runtime.Object) ([]ResourceInfo, error) {
			return processCrds(apiextensionsfake.NewClientset(obj), fakedynamic.NewSimpleDynamicClient(runtime.NewScheme()), &filters.Options{})
		}},
		{"DaemonSet", CreateTestDaemonSet(testNamespace, "test-daemonset", AppLabels, &appsv1.DaemonSetStatus{CurrentNumberScheduled: 1}), namespaced(processNamespaceDaemonSets)},
		{"Deployment", CreateTestDeployment(testNamespace, "test-deployment", 1, AppLabels), namespaced(processNamespaceDeployments)},
		{"HPA", CreateTestHpa(testNamespace, "test-hpa", "test-deployment", 1, 1, AppLabels), namespaced(processNamespaceHpas)},
		{"Ingress", CreateTestIngress(testNamespace, "test-ingress", "test-service", "test-secret", AppLabels), namespaced(processNamespaceIngresses)},
		{"Job", CreateTestJob(testNamespace, "test-job", &batchv1.JobStatus{}, AppLabels), namespaced(processNamespaceJobs)},
		{"NetworkPolicy", CreateTestNetworkPolicy("test-netpol", testNamespace, AppLabels, metav1.LabelSelector{}, nil, nil), namespaced(processNamespaceNetworkPolicies)},
		{"PDB", CreateTestPdb(testNamespace, "test-pdb", AppLabels, AppLabels), namespaced(processNamespacePdbs)},
		{"Pod", CreateTestPod(testNamespace, "test-pod", "", nil, AppLabels), namespaced(processNamespacePods)},
		{"PriorityClass", CreateTestPriorityClass("test-priority-class", 1000), clusterScoped(processPriorityClasses)},
		{"PV", CreateTestPv("test-pv", "Bound", AppLabels, "test-sc"), clusterScoped(processPvs)},
		{"PVC", CreateTestPvc(testNamespace, "test-pvc", AppLabels, "test-sc"), namespaced(processNamespacePvcs)},
		{"ReplicaSet", CreateTestReplicaSet(testNamespace, "test-replicaset", ptrToInt32(1), &appsv1.ReplicaSetStatus{Replicas: 1}), namespaced(processNamespaceReplicaSets)},
		{"Role", CreateTestRole(testNamespace, "test-role", AppLabels), namespaced(processNamespaceRoles)},
		{"RoleBinding", CreateTestRoleBinding(testNamespace, "test-rb", "test-sa", CreateTestRoleRef("test-role")), func(obj runtime.Object) ([]ResourceInfo, error) {
			return processNamespaceRoleBindings(fake.NewClientset(obj), testNamespace, nil, &filters.Options{}, common.Opts{})
		}},
		{"Secret", CreateTestSecret(testNamespace, "test-secret", AppLabels), func(obj runtime.Object) ([]ResourceInfo, error) {
			return processNamespaceSecret(fake.NewClientset(obj), testNamespace, nil, &filters.Options{}, common.Opts{})
		}},
		{"Service", CreateTestService(testNamespace, "test-service"), namespaced(processNamespaceServices)},
		{"ServiceAccount", CreateTestServiceAccount(testNamespace, "test-sa", AppLabels), namespaced(processNamespaceSA)},
		{"StatefulSet", CreateTestStatefulSet(testNamespace, "test-statefulset", 1, AppLabels), namespaced(processNamespaceStatefulSets)},
		{"StorageClass", CreateTestStorageClass("test-sc", "test-provisioner"), clusterScoped(processStorageClasses)},
		{"VolumeAttachment", CreateTestVolumeAttachment("test-va", "test-attacher", "test-node", "test-pv"), clusterScoped(processVolumeAttachments)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.object.SetFinalizers([]string{"example.com/finalizer"})
			tt.object.SetDeletionTimestamp(&metav1.Time{Time: time.Now()})

			result, err := tt.process(tt.object.(runtime.Object))
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}

			expected := []ResourceInfo{{Name: tt.object.GetName(), Reason: pendingDeletionReason}}
			if !slices.Equal(result, expected) {
				t.Errorf("Expected %v, got %v", expected, result)
			}
		})
	}
}
