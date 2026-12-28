package resources

import (
	"context"
	"slices"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/testutils"
)

func TestProcessReportsResourcesPendingDeletion(t *testing.T) {
	namespaced := func(process func(kubernetes.Interface, string, *filters.Options, common.Opts) ([]core.ResourceInfo, error)) func(runtime.Object) ([]core.ResourceInfo, error) {
		return func(obj runtime.Object) ([]core.ResourceInfo, error) {
			return process(fake.NewClientset(obj), testutils.TestNamespace, &filters.Options{}, common.Opts{})
		}
	}
	clusterScoped := func(process func(kubernetes.Interface, *filters.Options) ([]core.ResourceInfo, error)) func(runtime.Object) ([]core.ResourceInfo, error) {
		return func(obj runtime.Object) ([]core.ResourceInfo, error) {
			return process(fake.NewClientset(obj), &filters.Options{})
		}
	}

	tests := []struct {
		name    string
		object  metav1.Object
		process func(runtime.Object) ([]core.ResourceInfo, error)
	}{
		{"ClusterRoleBinding", testutils.CreateTestClusterRoleBinding(testutils.TestNamespace, "test-crb", "test-sa"), func(obj runtime.Object) ([]core.ResourceInfo, error) {
			return processClusterRoleBindings(fake.NewClientset(obj), &filters.Options{}, common.Opts{})
		}},
		{"ClusterRole", testutils.CreateTestClusterRole("test-cluster-role", testutils.AppLabels), clusterScoped(processClusterRoles)},
		{"ConfigMap", testutils.CreateTestConfigmap(testutils.TestNamespace, "test-configmap", testutils.AppLabels), func(obj runtime.Object) ([]core.ResourceInfo, error) {
			return processNamespaceCM(fake.NewClientset(obj), noServiceMonitors(), testutils.TestNamespace, &filters.Options{}, common.Opts{})
		}},
		{"DaemonSet", testutils.CreateTestDaemonSet(testutils.TestNamespace, "test-daemonset", testutils.AppLabels, &appsv1.DaemonSetStatus{CurrentNumberScheduled: 1}), namespaced(processNamespaceDaemonSets)},
		{"Deployment", testutils.CreateTestDeployment(testutils.TestNamespace, "test-deployment", 1, testutils.AppLabels), namespaced(processNamespaceDeployments)},
		{"HPA", testutils.CreateTestHpa(testutils.TestNamespace, "test-hpa", "test-deployment", 1, 1, testutils.AppLabels), namespaced(processNamespaceHpas)},
		{"Ingress", testutils.CreateTestIngress(testutils.TestNamespace, "test-ingress", "test-service", "test-secret", testutils.AppLabels), namespaced(processNamespaceIngresses)},
		{"Job", testutils.CreateTestJob(testutils.TestNamespace, "test-job", &batchv1.JobStatus{}, testutils.AppLabels), namespaced(processNamespaceJobs)},
		{"NetworkPolicy", testutils.CreateTestNetworkPolicy("test-netpol", testutils.TestNamespace, testutils.AppLabels, metav1.LabelSelector{}, nil, nil), namespaced(processNamespaceNetworkPolicies)},
		{"PDB", testutils.CreateTestPdb(testutils.TestNamespace, "test-pdb", testutils.AppLabels, testutils.AppLabels), namespaced(processNamespacePdbs)},
		{"Pod", testutils.CreateTestPod(testutils.TestNamespace, "test-pod", "", nil, testutils.AppLabels), namespaced(processNamespacePods)},
		{"PriorityClass", testutils.CreateTestPriorityClass("test-priority-class", 1000), clusterScoped(processPriorityClasses)},
		{"PV", testutils.CreateTestPv("test-pv", "Bound", testutils.AppLabels, "test-sc"), clusterScoped(processPvs)},
		{"PVC", testutils.CreateTestPvc(testutils.TestNamespace, "test-pvc", testutils.AppLabels, "test-sc"), namespaced(processNamespacePvcs)},
		{"ReplicaSet", testutils.CreateTestReplicaSet(testutils.TestNamespace, "test-replicaset", testutils.PtrToInt32(1), &appsv1.ReplicaSetStatus{Replicas: 1}), namespaced(processNamespaceReplicaSets)},
		{"Role", testutils.CreateTestRole(testutils.TestNamespace, "test-role", testutils.AppLabels), namespaced(processNamespaceRoles)},
		{"RoleBinding", testutils.CreateTestRoleBinding(testutils.TestNamespace, "test-rb", "test-sa", testutils.CreateTestRoleRef("test-role")), func(obj runtime.Object) ([]core.ResourceInfo, error) {
			return processNamespaceRoleBindings(fake.NewClientset(obj), testutils.TestNamespace, nil, &filters.Options{}, common.Opts{})
		}},
		{"Secret", testutils.CreateTestSecret(testutils.TestNamespace, "test-secret", testutils.AppLabels), func(obj runtime.Object) ([]core.ResourceInfo, error) {
			return processNamespaceSecret(fake.NewClientset(obj), noServiceMonitors(), testutils.TestNamespace, nil, &filters.Options{}, common.Opts{})
		}},
		{"Service", testutils.CreateTestService(testutils.TestNamespace, "test-service"), namespaced(processNamespaceServices)},
		{"ServiceAccount", testutils.CreateTestServiceAccount(testutils.TestNamespace, "test-sa", testutils.AppLabels), namespaced(processNamespaceSA)},
		{"StatefulSet", testutils.CreateTestStatefulSet(testutils.TestNamespace, "test-statefulset", 1, testutils.AppLabels), namespaced(processNamespaceStatefulSets)},
		{"StorageClass", testutils.CreateTestStorageClass("test-sc", "test-provisioner"), clusterScoped(processStorageClasses)},
		{"VolumeAttachment", testutils.CreateTestVolumeAttachment("test-va", "test-attacher", "test-node", "test-pv"), clusterScoped(processVolumeAttachments)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.object.SetFinalizers([]string{"example.com/finalizer"})
			tt.object.SetDeletionTimestamp(&metav1.Time{Time: time.Now()})

			result, err := tt.process(tt.object.(runtime.Object))
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}

			expected := []core.ResourceInfo{{Name: tt.object.GetName(), Reason: core.PendingDeletionReason}}
			if !slices.Equal(result, expected) {
				t.Errorf("Expected %v, got %v", expected, result)
			}
		})
	}
}

func TestProcessNetworkPoliciesWithDeleteReturnsDeletedEntries(t *testing.T) {
	netpol := &networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{
		Name: "unused-netpol", Namespace: testutils.TestNamespace, Labels: testutils.UnusedLabels,
	}}
	clientset := fake.NewClientset(netpol)
	opts := common.Opts{DeleteFlag: true, NoInteractive: true}

	diff, err := processNamespaceNetworkPolicies(clientset, testutils.TestNamespace, &filters.Options{}, opts)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	expected := core.ResourceInfo{Name: "unused-netpol-DELETED", Reason: core.UnusedLabelReason}
	if len(diff) != 1 || diff[0] != expected {
		t.Errorf("Expected [%v], got %v", expected, diff)
	}
	if _, err := clientset.NetworkingV1().NetworkPolicies(testutils.TestNamespace).Get(context.TODO(), "unused-netpol", metav1.GetOptions{}); !apierrors.IsNotFound(err) {
		t.Errorf("Expected the network policy to be deleted, got %v", err)
	}
}

func TestProcessNamespaceJobsWithPendingDeletionReasonButNotTerminating(t *testing.T) {
	// A suspended Job reports its condition message as the reason.
	job := testutils.CreateTestJob(testutils.TestNamespace, "suspended-job", &batchv1.JobStatus{
		Conditions: []batchv1.JobCondition{{Type: batchv1.JobSuspended, Status: corev1.ConditionTrue, Message: core.PendingDeletionReason}},
	}, testutils.AppLabels)
	job.Finalizers = []string{"example.com/finalizer"}
	clientset := fake.NewClientset(job)

	diff, err := processNamespaceJobs(clientset, testutils.TestNamespace, &filters.Options{}, common.Opts{DeleteFlag: true, NoInteractive: true})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	expected := core.ResourceInfo{Name: "suspended-job-DELETED", Reason: core.PendingDeletionReason}
	if len(diff) != 1 || diff[0] != expected {
		t.Errorf("Expected [%v], got %v", expected, diff)
	}
	if !testutils.HasVerb(clientset, "delete") {
		t.Errorf("Expected a delete call, got actions %v", testutils.ActionVerbs(clientset))
	}
	if testutils.HasVerb(clientset, "update") || testutils.HasVerb(clientset, "patch") {
		t.Errorf("Expected no update or patch call, got actions %v", testutils.ActionVerbs(clientset))
	}
}

func TestProcessWithDeleteClearsFinalizersOfPendingDeletion(t *testing.T) {
	clientset := fake.NewClientset(&appsv1.Deployment{ObjectMeta: testutils.StuckMeta(testutils.TestNamespace, "stuck-deployment")})
	opts := common.Opts{DeleteFlag: true, NoInteractive: true}

	diff, err := processNamespaceDeployments(clientset, testutils.TestNamespace, &filters.Options{}, opts)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	expected := core.ResourceInfo{Name: "stuck-deployment-DELETED", Reason: core.PendingDeletionReason}
	if len(diff) != 1 || diff[0] != expected {
		t.Errorf("Expected [%v], got %v", expected, diff)
	}
	deployment, err := clientset.AppsV1().Deployments(testutils.TestNamespace).Get(context.TODO(), "stuck-deployment", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("Error getting deployment: %v", err)
	}
	if len(deployment.Finalizers) != 0 {
		t.Errorf("Expected finalizers to be cleared, got %v", deployment.Finalizers)
	}
	if testutils.HasVerb(clientset, "delete") || testutils.HasVerb(clientset, "patch") {
		t.Errorf("Expected no delete or patch call, got actions %v", testutils.ActionVerbs(clientset))
	}
}
