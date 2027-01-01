package kor

import (
	"slices"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	apiextensionsv1 "k8s.io/apiextensions-api/pkg/apis/apiextensions/v1"
	apiextensionsfake "k8s.io/apiextensions-api/pkg/client/clientset/clientset/fake"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	fakedynamic "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"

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
		{"ConfigMap", CreateTestConfigMap(testNamespace, "test-configmap", AppLabels), namespaced(processNamespaceConfigMaps)},
		{"CRD", &apiextensionsv1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{Name: "testresources.example.com"}}, func(obj runtime.Object) ([]ResourceInfo, error) {
			return processCRDs(apiextensionsfake.NewClientset(obj), fakedynamic.NewSimpleDynamicClient(runtime.NewScheme()), &filters.Options{})
		}},
		{"DaemonSet", CreateTestDaemonSet(testNamespace, "test-daemonset", AppLabels, &appsv1.DaemonSetStatus{CurrentNumberScheduled: 1}), namespaced(processNamespaceDaemonSets)},
		{"Deployment", CreateTestDeployment(testNamespace, "test-deployment", 1, AppLabels), namespaced(processNamespaceDeployments)},
		{"HPA", CreateTestHPA(testNamespace, "test-hpa", "test-deployment", 1, 1, AppLabels), namespaced(processNamespaceHPAs)},
		{"Ingress", CreateTestIngress(testNamespace, "test-ingress", "test-service", "test-secret", AppLabels), namespaced(processNamespaceIngresses)},
		{"Job", CreateTestJob(testNamespace, "test-job", &batchv1.JobStatus{}, AppLabels), namespaced(processNamespaceJobs)},
		{"NetworkPolicy", CreateTestNetworkPolicy("test-netpol", testNamespace, AppLabels, metav1.LabelSelector{}, nil, nil), namespaced(processNamespaceNetworkPolicies)},
		{"PDB", CreateTestPDB(testNamespace, "test-pdb", AppLabels, AppLabels), namespaced(processNamespacePDBs)},
		{"Pod", CreateTestPod(testNamespace, "test-pod", "", nil, AppLabels), namespaced(processNamespacePods)},
		{"PriorityClass", CreateTestPriorityClass("test-priority-class", 1000), clusterScoped(processPriorityClasses)},
		{"PV", CreateTestPV("test-pv", "Bound", AppLabels, "test-sc"), clusterScoped(processPVs)},
		{"PVC", CreateTestPVC(testNamespace, "test-pvc", AppLabels, "test-sc"), namespaced(processNamespacePVCs)},
		{"ReplicaSet", CreateTestReplicaSet(testNamespace, "test-replicaset", ptrToInt32(1), &appsv1.ReplicaSetStatus{Replicas: 1}), namespaced(processNamespaceReplicaSets)},
		{"Role", CreateTestRole(testNamespace, "test-role", AppLabels), namespaced(processNamespaceRoles)},
		{"RoleBinding", CreateTestRoleBinding(testNamespace, "test-rb", "test-sa", CreateTestRoleRef("test-role")), func(obj runtime.Object) ([]ResourceInfo, error) {
			return processNamespaceRoleBindings(fake.NewClientset(obj), testNamespace, nil, &filters.Options{}, common.Opts{})
		}},
		{"Secret", CreateTestSecret(testNamespace, "test-secret", AppLabels), func(obj runtime.Object) ([]ResourceInfo, error) {
			return processNamespaceSecret(fake.NewClientset(obj), testNamespace, nil, &filters.Options{}, common.Opts{})
		}},
		{"Service", CreateTestService(testNamespace, "test-service"), namespaced(processNamespaceServices)},
		{"ServiceAccount", CreateTestServiceAccount(testNamespace, "test-sa", AppLabels), func(obj runtime.Object) ([]ResourceInfo, error) {
			return processNamespaceServiceAccounts(fake.NewClientset(obj), testNamespace, nil, &filters.Options{}, common.Opts{})
		}},
		{"StatefulSet", CreateTestStatefulSet(testNamespace, "test-statefulset", 1, AppLabels), namespaced(processNamespaceStatefulSets)},
		{"StorageClass", CreateTestStorageClass("test-sc", "test-provisioner"), clusterScoped(processStorageClasses)},
		{"IngressClass", CreateTestIngressClass("test-ingressclass", "example.com/ingress"), clusterScoped(processIngressClasses)},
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
