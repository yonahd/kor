package core

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	schedulingv1 "k8s.io/api/scheduling/v1"
	storagev1 "k8s.io/api/storage/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes"
	fake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/yonahd/kor/pkg/testutils"
)

func TestDeleteResource(t *testing.T) {
	clientset := fake.NewClientset()

	configmap1 := testutils.CreateTestConfigmap(testutils.TestNamespace, "configmap-1", testutils.AppLabels)
	_, err := clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Create(context.TODO(), configmap1, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake configmap: %v", err)
	}
	configmap2 := testutils.CreateTestConfigmap(testutils.TestNamespace, "configmap-2", testutils.AppLabels)
	_, err = clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Create(context.TODO(), configmap2, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake configmap: %v", err)
	}

	tests := []struct {
		name          string
		diff          []ResourceInfo
		resourceType  string
		expectedDiff  []ResourceInfo
		expectedError bool
	}{
		{
			name: "Test deletion confirmation",
			diff: []ResourceInfo{
				{Name: configmap1.Name, Reason: "ConfigMap is not used in any pod or container"},
				{Name: configmap2.Name, Reason: "Marked with unused label"},
			},
			resourceType: "ConfigMap",
			expectedDiff: []ResourceInfo{
				{Name: configmap1.Name + "-DELETED", Reason: "ConfigMap is not used in any pod or container"},
				{Name: configmap2.Name + "-DELETED", Reason: "Marked with unused label"},
			},
			expectedError: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			deletedDiff, _ := DeleteResource(context.Background(), test.diff, clientset, testutils.TestNamespace, test.resourceType, true)
			for i, deleted := range deletedDiff {
				if deleted != test.expectedDiff[i] {
					t.Errorf("Expected: %s, Got: %s", test.expectedDiff[i], deleted)
				}
			}
		})
	}
}

func TestDeleteResourceCmd(t *testing.T) {
	deleteMap := DeleteResourceCmd(context.Background())
	if deleteMap == nil {
		t.Fatal("DeleteResourceCmd returned nil map")
	}

	clientset := fake.NewClientset()

	tests := []struct {
		name   string
		create func(clientset kubernetes.Interface) (string, error)
		exists func(clientset kubernetes.Interface, name string) bool
	}{
		{
			name: "ConfigMap",
			create: func(clientset kubernetes.Interface) (string, error) {
				cm := testutils.CreateTestConfigmap(testutils.TestNamespace, "configmap-1", testutils.AppLabels)
				_, err := clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Create(context.TODO(), cm, metav1.CreateOptions{})
				return cm.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "Secret",
			create: func(clientset kubernetes.Interface) (string, error) {
				secret := testutils.CreateTestSecret(testutils.TestNamespace, "secret-1", testutils.AppLabels)
				_, err := clientset.CoreV1().Secrets(testutils.TestNamespace).Create(context.TODO(), secret, metav1.CreateOptions{})
				return secret.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.CoreV1().Secrets(testutils.TestNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "Service",
			create: func(clientset kubernetes.Interface) (string, error) {
				service := testutils.CreateTestService(testutils.TestNamespace, "service-1")
				_, err := clientset.CoreV1().Services(testutils.TestNamespace).Create(context.TODO(), service, metav1.CreateOptions{})
				return service.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.CoreV1().Services(testutils.TestNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "Deployment",
			create: func(clientset kubernetes.Interface) (string, error) {
				deployment := testutils.CreateTestDeployment(testutils.TestNamespace, "deployment-1", 1, testutils.AppLabels)
				_, err := clientset.AppsV1().Deployments(testutils.TestNamespace).Create(context.TODO(), deployment, metav1.CreateOptions{})
				return deployment.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.AppsV1().Deployments(testutils.TestNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "HPA",
			create: func(clientset kubernetes.Interface) (string, error) {
				hpa := &autoscalingv2.HorizontalPodAutoscaler{
					ObjectMeta: metav1.ObjectMeta{Namespace: testutils.TestNamespace, Name: "hpa-1"},
				}
				_, err := clientset.AutoscalingV2().HorizontalPodAutoscalers(testutils.TestNamespace).Create(context.TODO(), hpa, metav1.CreateOptions{})
				return hpa.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.AutoscalingV2().HorizontalPodAutoscalers(testutils.TestNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "Ingress",
			create: func(clientset kubernetes.Interface) (string, error) {
				ingress := testutils.CreateTestIngress(testutils.TestNamespace, "ingress-1", "service-1", "", testutils.AppLabels)
				_, err := clientset.NetworkingV1().Ingresses(testutils.TestNamespace).Create(context.TODO(), ingress, metav1.CreateOptions{})
				return ingress.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.NetworkingV1().Ingresses(testutils.TestNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "PDB",
			create: func(clientset kubernetes.Interface) (string, error) {
				pdb := &policyv1.PodDisruptionBudget{
					ObjectMeta: metav1.ObjectMeta{Namespace: testutils.TestNamespace, Name: "pdb-1"},
				}
				_, err := clientset.PolicyV1().PodDisruptionBudgets(testutils.TestNamespace).Create(context.TODO(), pdb, metav1.CreateOptions{})
				return pdb.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.PolicyV1().PodDisruptionBudgets(testutils.TestNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "Role",
			create: func(clientset kubernetes.Interface) (string, error) {
				role := testutils.CreateTestRole(testutils.TestNamespace, "role-1", testutils.AppLabels)
				_, err := clientset.RbacV1().Roles(testutils.TestNamespace).Create(context.TODO(), role, metav1.CreateOptions{})
				return role.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.RbacV1().Roles(testutils.TestNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "ClusterRole",
			create: func(clientset kubernetes.Interface) (string, error) {
				role := testutils.CreateTestClusterRole("cluster-role-1", testutils.AppLabels)
				_, err := clientset.RbacV1().ClusterRoles().Create(context.TODO(), role, metav1.CreateOptions{})
				return role.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.RbacV1().ClusterRoles().Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "ClusterRoleBinding",
			create: func(clientset kubernetes.Interface) (string, error) {
				binding := testutils.CreateTestClusterRoleBinding(testutils.TestNamespace, "cluster-role-binding-1", "service-account-1")
				_, err := clientset.RbacV1().ClusterRoleBindings().Create(context.TODO(), binding, metav1.CreateOptions{})
				return binding.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.RbacV1().ClusterRoleBindings().Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "PVC",
			create: func(clientset kubernetes.Interface) (string, error) {
				pvc := testutils.CreateTestPvc(testutils.TestNamespace, "pvc-1", testutils.AppLabels, "standard")
				_, err := clientset.CoreV1().PersistentVolumeClaims(testutils.TestNamespace).Create(context.TODO(), pvc, metav1.CreateOptions{})
				return pvc.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.CoreV1().PersistentVolumeClaims(testutils.TestNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "StatefulSet",
			create: func(clientset kubernetes.Interface) (string, error) {
				ss := testutils.CreateTestStatefulSet(testutils.TestNamespace, "statefulset-1", 1, testutils.AppLabels)
				_, err := clientset.AppsV1().StatefulSets(testutils.TestNamespace).Create(context.TODO(), ss, metav1.CreateOptions{})
				return ss.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.AppsV1().StatefulSets(testutils.TestNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "ServiceAccount",
			create: func(clientset kubernetes.Interface) (string, error) {
				sa := testutils.CreateTestServiceAccount(testutils.TestNamespace, "service-account-1", testutils.AppLabels)
				_, err := clientset.CoreV1().ServiceAccounts(testutils.TestNamespace).Create(context.TODO(), sa, metav1.CreateOptions{})
				return sa.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.CoreV1().ServiceAccounts(testutils.TestNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "PV",
			create: func(clientset kubernetes.Interface) (string, error) {
				pv := testutils.CreateTestPv("pv-1", "Bound", testutils.AppLabels, "standard")
				_, err := clientset.CoreV1().PersistentVolumes().Create(context.TODO(), pv, metav1.CreateOptions{})
				return pv.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.CoreV1().PersistentVolumes().Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "Pod",
			create: func(clientset kubernetes.Interface) (string, error) {
				pod := testutils.CreateTestPod(testutils.TestNamespace, "pod-1", "", nil, testutils.AppLabels)
				_, err := clientset.CoreV1().Pods(testutils.TestNamespace).Create(context.TODO(), pod, metav1.CreateOptions{})
				return pod.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.CoreV1().Pods(testutils.TestNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "Job",
			create: func(clientset kubernetes.Interface) (string, error) {
				job := testutils.CreateTestJob(testutils.TestNamespace, "job-1", &batchv1.JobStatus{}, testutils.AppLabels)
				_, err := clientset.BatchV1().Jobs(testutils.TestNamespace).Create(context.TODO(), job, metav1.CreateOptions{})
				return job.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.BatchV1().Jobs(testutils.TestNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "ReplicaSet",
			create: func(clientset kubernetes.Interface) (string, error) {
				replicas := int32(1)
				rs := testutils.CreateTestReplicaSet(testutils.TestNamespace, "replicaset-1", &replicas, &appsv1.ReplicaSetStatus{})
				_, err := clientset.AppsV1().ReplicaSets(testutils.TestNamespace).Create(context.TODO(), rs, metav1.CreateOptions{})
				return rs.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.AppsV1().ReplicaSets(testutils.TestNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "DaemonSet",
			create: func(clientset kubernetes.Interface) (string, error) {
				ds := testutils.CreateTestDaemonSet(testutils.TestNamespace, "daemonset-1", testutils.AppLabels, &appsv1.DaemonSetStatus{})
				_, err := clientset.AppsV1().DaemonSets(testutils.TestNamespace).Create(context.TODO(), ds, metav1.CreateOptions{})
				return ds.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.AppsV1().DaemonSets(testutils.TestNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "StorageClass",
			create: func(clientset kubernetes.Interface) (string, error) {
				sc := testutils.CreateTestStorageClass("storage-class-1", "kubernetes.io/no-provisioner")
				_, err := clientset.StorageV1().StorageClasses().Create(context.TODO(), sc, metav1.CreateOptions{})
				return sc.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.StorageV1().StorageClasses().Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "NetworkPolicy",
			create: func(clientset kubernetes.Interface) (string, error) {
				np := testutils.CreateTestNetworkPolicy("network-policy-1", testutils.TestNamespace, testutils.AppLabels, metav1.LabelSelector{}, nil, nil)
				_, err := clientset.NetworkingV1().NetworkPolicies(testutils.TestNamespace).Create(context.TODO(), np, metav1.CreateOptions{})
				return np.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.NetworkingV1().NetworkPolicies(testutils.TestNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "RoleBinding",
			create: func(clientset kubernetes.Interface) (string, error) {
				rb := testutils.CreateTestRoleBinding(testutils.TestNamespace, "role-binding-1", "service-account-1", testutils.CreateTestRoleRef("role-1"))
				_, err := clientset.RbacV1().RoleBindings(testutils.TestNamespace).Create(context.TODO(), rb, metav1.CreateOptions{})
				return rb.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.RbacV1().RoleBindings(testutils.TestNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "VolumeAttachment",
			create: func(clientset kubernetes.Interface) (string, error) {
				va := testutils.CreateTestVolumeAttachment("volume-attachment-1", "test-attacher", "test-node", "pv-1")
				_, err := clientset.StorageV1().VolumeAttachments().Create(context.TODO(), va, metav1.CreateOptions{})
				return va.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.StorageV1().VolumeAttachments().Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "PriorityClass",
			create: func(clientset kubernetes.Interface) (string, error) {
				pc := testutils.CreateTestPriorityClass("priority-class-1", 100)
				_, err := clientset.SchedulingV1().PriorityClasses().Create(context.TODO(), pc, metav1.CreateOptions{})
				return pc.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.SchedulingV1().PriorityClasses().Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			deleteFunc, ok := deleteMap[test.name]
			if !ok {
				t.Errorf("Expected delete function for %s", test.name)
				return
			}
			name, err := test.create(clientset)
			if err != nil {
				t.Fatalf("Error creating %s: %v", test.name, err)
			}
			if err := deleteFunc(clientset, testutils.TestNamespace, name); err != nil {
				t.Errorf("Expected no error deleting %s, got %v", test.name, err)
				return
			}
			if test.exists(clientset, name) {
				t.Errorf("Expected %s %q to be deleted", test.name, name)
			}
		})
	}
}

func TestDeleteResourceUnsupportedType(t *testing.T) {
	clientset := fake.NewClientset()

	diff := []ResourceInfo{{Name: "test-resource"}}
	deletedDiff, err := DeleteResource(context.Background(), diff, clientset, testutils.TestNamespace, "UnsupportedType", true)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if len(deletedDiff) != 0 {
		t.Errorf("Expected no resources deleted, got %v", deletedDiff)
	}
}

func TestGetResource(t *testing.T) {
	clientset := fake.NewClientset()
	_, err := clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Create(context.TODO(), testutils.CreateTestConfigmap(testutils.TestNamespace, "configmap-1", testutils.AppLabels), metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake configmap: %v", err)
	}

	resource, err := getResource(context.Background(), clientset, testutils.TestNamespace, "ConfigMap", "configmap-1")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if _, ok := resource.(*corev1.ConfigMap); !ok {
		t.Errorf("Expected *corev1.ConfigMap, got %T", resource)
	}

	_, err = getResource(context.Background(), clientset, testutils.TestNamespace, "UnsupportedType", "configmap-1")
	if err == nil {
		t.Error("Expected error for unsupported resource type")
	}

	_, err = getResource(context.Background(), clientset, testutils.TestNamespace, "ConfigMap", "missing")
	if err == nil {
		t.Error("Expected error for missing resource")
	}
}

func TestFlagResource(t *testing.T) {
	clientset := fake.NewClientset()
	_, err := clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Create(context.TODO(), testutils.CreateTestConfigmap(testutils.TestNamespace, "configmap-1", testutils.AppLabels), metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake configmap: %v", err)
	}

	err = FlagResource(context.Background(), clientset, testutils.TestNamespace, "ConfigMap", "configmap-1")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	cm, err := clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Get(context.TODO(), "configmap-1", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("Error getting configmap: %v", err)
	}
	if cm.Labels["kor/used"] != "true" {
		t.Errorf("Expected configmap flagged as used, got labels %v", cm.Labels)
	}

	err = FlagResource(context.Background(), clientset, testutils.TestNamespace, "UnsupportedType", "configmap-1")
	if err == nil {
		t.Error("Expected error for unsupported resource type")
	}
}

func TestUpdateResource(t *testing.T) {
	clientset := fake.NewClientset()
	_, err := clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Create(context.TODO(), testutils.CreateTestConfigmap(testutils.TestNamespace, "configmap-1", testutils.AppLabels), metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake configmap: %v", err)
	}

	resource, err := getResource(context.Background(), clientset, testutils.TestNamespace, "ConfigMap", "configmap-1")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	cm := resource.(*corev1.ConfigMap)
	cm.Data = map[string]string{"updated": "true"}

	updated, err := updateResource(context.Background(), clientset, testutils.TestNamespace, "ConfigMap", cm)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if updatedData := updated.(*corev1.ConfigMap).Data["updated"]; updatedData != "true" {
		t.Errorf("Expected updated data, got %v", updatedData)
	}

	_, err = updateResource(context.Background(), clientset, testutils.TestNamespace, "UnsupportedType", cm)
	if err == nil {
		t.Error("Expected error for unsupported resource type")
	}
}

func TestDeletableTypesAreSupportedEverywhere(t *testing.T) {
	// Every type DeleteResource can delete must also be readable by getResource
	// and writable by updateResource, which FlagResource and the removal of
	// finalizers rely on.
	clientset := fake.NewClientset()
	for resourceType := range DeleteResourceCmd(context.Background()) {
		object, err := getResource(context.Background(), clientset, testutils.TestNamespace, resourceType, "missing")
		if !apierrors.IsNotFound(err) {
			t.Errorf("Expected a not found error from getResource for %s, got %v", resourceType, err)
			continue
		}
		object.(metav1.Object).SetName("missing")
		if _, err := updateResource(context.Background(), clientset, testutils.TestNamespace, resourceType, object); !apierrors.IsNotFound(err) {
			t.Errorf("Expected a not found error from updateResource for %s, got %v", resourceType, err)
		}
	}
}

func TestFlagResourceUsesTheListedAPIVersions(t *testing.T) {
	// The collectors list HPAs through autoscaling/v2 and PDBs through policy/v1
	// (policy/v1beta1 is gone on Kubernetes 1.25+), and the cluster-scoped kinds
	// below were not supported by getResource or updateResource.
	meta := func(namespace, name string) metav1.ObjectMeta {
		return metav1.ObjectMeta{Name: name, Namespace: namespace}
	}
	tests := []struct {
		resourceType string
		namespace    string
		name         string
		object       runtime.Object
		labels       func(clientset kubernetes.Interface, namespace, name string) (map[string]string, error)
	}{
		{
			resourceType: "HPA", namespace: testutils.TestNamespace, name: "hpa-1",
			object: &autoscalingv2.HorizontalPodAutoscaler{ObjectMeta: meta(testutils.TestNamespace, "hpa-1")},
			labels: func(c kubernetes.Interface, namespace, name string) (map[string]string, error) {
				obj, err := c.AutoscalingV2().HorizontalPodAutoscalers(namespace).Get(context.TODO(), name, metav1.GetOptions{})
				if err != nil {
					return nil, err
				}
				return obj.Labels, nil
			},
		},
		{
			resourceType: "PDB", namespace: testutils.TestNamespace, name: "pdb-1",
			object: &policyv1.PodDisruptionBudget{ObjectMeta: meta(testutils.TestNamespace, "pdb-1")},
			labels: func(c kubernetes.Interface, namespace, name string) (map[string]string, error) {
				obj, err := c.PolicyV1().PodDisruptionBudgets(namespace).Get(context.TODO(), name, metav1.GetOptions{})
				if err != nil {
					return nil, err
				}
				return obj.Labels, nil
			},
		},
		{
			resourceType: "VolumeAttachment", name: "va-1",
			object: &storagev1.VolumeAttachment{ObjectMeta: meta("", "va-1")},
			labels: func(c kubernetes.Interface, _, name string) (map[string]string, error) {
				obj, err := c.StorageV1().VolumeAttachments().Get(context.TODO(), name, metav1.GetOptions{})
				if err != nil {
					return nil, err
				}
				return obj.Labels, nil
			},
		},
		{
			resourceType: "PriorityClass", name: "pc-1",
			object: &schedulingv1.PriorityClass{ObjectMeta: meta("", "pc-1")},
			labels: func(c kubernetes.Interface, _, name string) (map[string]string, error) {
				obj, err := c.SchedulingV1().PriorityClasses().Get(context.TODO(), name, metav1.GetOptions{})
				if err != nil {
					return nil, err
				}
				return obj.Labels, nil
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.resourceType, func(t *testing.T) {
			clientset := fake.NewClientset(tc.object)
			if err := FlagResource(context.Background(), clientset, tc.namespace, tc.resourceType, tc.name); err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}
			labels, err := tc.labels(clientset, tc.namespace, tc.name)
			if err != nil {
				t.Fatalf("Error getting resource: %v", err)
			}
			if labels["kor/used"] != "true" {
				t.Errorf("Expected the resource flagged as used, got labels %v", labels)
			}
		})
	}
}

// withStdin runs fn with os.Stdin reading from input, for the interactive prompts.
func withStdin(t *testing.T, input string, fn func()) {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("Error creating pipe: %v", err)
	}
	if _, err := writer.WriteString(input); err != nil {
		t.Fatalf("Error writing stdin: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("Error closing stdin writer: %v", err)
	}

	original := os.Stdin
	os.Stdin = reader
	defer func() {
		os.Stdin = original
		_ = reader.Close()
	}()
	fn()
}

// updateActions returns the recorded update calls.
func updateActions(clientset *fake.Clientset) []k8stesting.UpdateAction {
	var updates []k8stesting.UpdateAction
	for _, action := range clientset.Actions() {
		if update, ok := action.(k8stesting.UpdateAction); ok {
			updates = append(updates, update)
		}
	}
	return updates
}

func assertNoMutation(t *testing.T, clientset *fake.Clientset) {
	t.Helper()
	for _, verb := range []string{"delete", "update", "patch"} {
		if testutils.HasVerb(clientset, verb) {
			t.Errorf("Expected no %s call, got actions %v", verb, testutils.ActionVerbs(clientset))
		}
	}
}

type pendingDeletionCase struct {
	resourceType string
	// resource is the plural resource name of the API call
	resource  string
	namespace string
	name      string
	// object builds the resource, stuck in deletion or not.
	object func(meta metav1.ObjectMeta) runtime.Object
	// finalizers reads the finalizers of the resource from the clientset.
	finalizers func(t *testing.T, clientset kubernetes.Interface, namespace, name string) []string
}

func pendingDeletionCases() []pendingDeletionCase {
	mustGet := func(t *testing.T, obj metav1.Object, err error) []string {
		t.Helper()
		if err != nil {
			t.Fatalf("Error getting resource: %v", err)
		}
		return obj.GetFinalizers()
	}
	return []pendingDeletionCase{
		{
			// namespaced, core client
			resourceType: "ConfigMap", resource: "configmaps", namespace: testutils.TestNamespace, name: "stuck-configmap",
			object: func(meta metav1.ObjectMeta) runtime.Object { return &corev1.ConfigMap{ObjectMeta: meta} },
			finalizers: func(t *testing.T, c kubernetes.Interface, namespace, name string) []string {
				obj, err := c.CoreV1().ConfigMaps(namespace).Get(context.TODO(), name, metav1.GetOptions{})
				return mustGet(t, obj, err)
			},
		},
		{
			// namespaced, apps client
			resourceType: "Deployment", resource: "deployments", namespace: testutils.TestNamespace, name: "stuck-deployment",
			object: func(meta metav1.ObjectMeta) runtime.Object { return &appsv1.Deployment{ObjectMeta: meta} },
			finalizers: func(t *testing.T, c kubernetes.Interface, namespace, name string) []string {
				obj, err := c.AppsV1().Deployments(namespace).Get(context.TODO(), name, metav1.GetOptions{})
				return mustGet(t, obj, err)
			},
		},
		{
			// namespaced, the collector lists autoscaling/v2
			resourceType: "HPA", resource: "horizontalpodautoscalers", namespace: testutils.TestNamespace, name: "stuck-hpa",
			object: func(meta metav1.ObjectMeta) runtime.Object {
				return &autoscalingv2.HorizontalPodAutoscaler{ObjectMeta: meta}
			},
			finalizers: func(t *testing.T, c kubernetes.Interface, namespace, name string) []string {
				obj, err := c.AutoscalingV2().HorizontalPodAutoscalers(namespace).Get(context.TODO(), name, metav1.GetOptions{})
				return mustGet(t, obj, err)
			},
		},
		{
			// namespaced, the collector lists policy/v1
			resourceType: "PDB", resource: "poddisruptionbudgets", namespace: testutils.TestNamespace, name: "stuck-pdb",
			object: func(meta metav1.ObjectMeta) runtime.Object { return &policyv1.PodDisruptionBudget{ObjectMeta: meta} },
			finalizers: func(t *testing.T, c kubernetes.Interface, namespace, name string) []string {
				obj, err := c.PolicyV1().PodDisruptionBudgets(namespace).Get(context.TODO(), name, metav1.GetOptions{})
				return mustGet(t, obj, err)
			},
		},
		{
			// cluster-scoped, core client
			resourceType: "PV", resource: "persistentvolumes", namespace: "", name: "stuck-pv",
			object: func(meta metav1.ObjectMeta) runtime.Object { return &corev1.PersistentVolume{ObjectMeta: meta} },
			finalizers: func(t *testing.T, c kubernetes.Interface, _, name string) []string {
				obj, err := c.CoreV1().PersistentVolumes().Get(context.TODO(), name, metav1.GetOptions{})
				return mustGet(t, obj, err)
			},
		},
		{
			// cluster-scoped, rbac client
			resourceType: "ClusterRole", resource: "clusterroles", namespace: "", name: "stuck-clusterrole",
			object: func(meta metav1.ObjectMeta) runtime.Object { return &rbacv1.ClusterRole{ObjectMeta: meta} },
			finalizers: func(t *testing.T, c kubernetes.Interface, _, name string) []string {
				obj, err := c.RbacV1().ClusterRoles().Get(context.TODO(), name, metav1.GetOptions{})
				return mustGet(t, obj, err)
			},
		},
		{
			// cluster-scoped, scheduling client
			resourceType: "PriorityClass", resource: "priorityclasses", namespace: "", name: "stuck-priorityclass",
			object: func(meta metav1.ObjectMeta) runtime.Object { return &schedulingv1.PriorityClass{ObjectMeta: meta} },
			finalizers: func(t *testing.T, c kubernetes.Interface, _, name string) []string {
				obj, err := c.SchedulingV1().PriorityClasses().Get(context.TODO(), name, metav1.GetOptions{})
				return mustGet(t, obj, err)
			},
		},
		{
			// cluster-scoped, storage client
			resourceType: "VolumeAttachment", resource: "volumeattachments", namespace: "", name: "stuck-volumeattachment",
			object: func(meta metav1.ObjectMeta) runtime.Object { return &storagev1.VolumeAttachment{ObjectMeta: meta} },
			finalizers: func(t *testing.T, c kubernetes.Interface, _, name string) []string {
				obj, err := c.StorageV1().VolumeAttachments().Get(context.TODO(), name, metav1.GetOptions{})
				return mustGet(t, obj, err)
			},
		},
	}
}

func TestDeleteResourceClearsFinalizersOfPendingDeletion(t *testing.T) {
	for _, tc := range pendingDeletionCases() {
		t.Run(tc.resourceType, func(t *testing.T) {
			clientset := fake.NewClientset(tc.object(testutils.StuckMeta(tc.namespace, tc.name)))
			diff := []ResourceInfo{{Name: tc.name, Reason: PendingDeletionReason}}

			result, err := DeleteResource(context.Background(), diff, clientset, tc.namespace, tc.resourceType, true)
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}

			expected := ResourceInfo{Name: tc.name + "-DELETED", Reason: PendingDeletionReason}
			if len(result) != 1 || result[0] != expected {
				t.Errorf("Expected [%v], got %v", expected, result)
			}

			// exactly one get and one update, and nothing else
			actions := clientset.Actions()
			if len(actions) != 2 || actions[0].GetVerb() != "get" || actions[1].GetVerb() != "update" {
				t.Fatalf("Expected one get and one update call, got %v", actions)
			}
			for _, action := range actions {
				if action.GetResource().Resource != tc.resource || action.GetNamespace() != tc.namespace {
					t.Errorf("Expected %s of %s in namespace %q, got %s in namespace %q",
						action.GetVerb(), tc.resource, tc.namespace, action.GetResource().Resource, action.GetNamespace())
				}
			}
			if name := actions[0].(k8stesting.GetAction).GetName(); name != tc.name {
				t.Errorf("Expected get of %q, got %q", tc.name, name)
			}
			updated := actions[1].(k8stesting.UpdateAction).GetObject().(metav1.Object)
			if updated.GetName() != tc.name || updated.GetResourceVersion() != testutils.StuckResourceVersion || len(updated.GetFinalizers()) != 0 {
				t.Errorf("Expected update of %q without finalizers at resourceVersion %s, got %q with finalizers %v at resourceVersion %q",
					tc.name, testutils.StuckResourceVersion, updated.GetName(), updated.GetFinalizers(), updated.GetResourceVersion())
			}
			if finalizers := tc.finalizers(t, clientset, tc.namespace, tc.name); len(finalizers) != 0 {
				t.Errorf("Expected finalizers to be cleared, got %v", finalizers)
			}
		})
	}
}

func TestDeleteResourceDeletesObjectsNotPendingDeletion(t *testing.T) {
	for _, tc := range pendingDeletionCases() {
		t.Run(tc.resourceType, func(t *testing.T) {
			// A finalizer without a deletion timestamp is not stuck, and neither is
			// an entry with another reason, so both take the regular delete path.
			meta := metav1.ObjectMeta{Name: tc.name, Namespace: tc.namespace, Finalizers: []string{"example.com/finalizer"}}
			clientset := fake.NewClientset(tc.object(meta))
			diff := []ResourceInfo{{Name: tc.name, Reason: "Marked with unused label"}}

			result, err := DeleteResource(context.Background(), diff, clientset, tc.namespace, tc.resourceType, true)
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}

			expected := ResourceInfo{Name: tc.name + "-DELETED", Reason: "Marked with unused label"}
			if len(result) != 1 || result[0] != expected {
				t.Errorf("Expected %v, got %v", expected, result)
			}
			if !testutils.HasVerb(clientset, "delete") {
				t.Errorf("Expected a delete call, got actions %v", testutils.ActionVerbs(clientset))
			}
			if testutils.HasVerb(clientset, "update") || testutils.HasVerb(clientset, "patch") {
				t.Errorf("Expected no update or patch call, got actions %v", testutils.ActionVerbs(clientset))
			}
		})
	}
}

func TestDeleteResourceFallsBackToDeleteWhenNotTerminating(t *testing.T) {
	// The reason is only a hint. An object that is not terminating (for example a
	// Job whose condition message equals the finalizer reason) is deleted as
	// usual and keeps its place in the result, and no finalizer is touched.
	for _, tc := range pendingDeletionCases() {
		t.Run(tc.resourceType, func(t *testing.T) {
			meta := metav1.ObjectMeta{Name: tc.name, Namespace: tc.namespace, Finalizers: []string{"example.com/finalizer"}}
			clientset := fake.NewClientset(tc.object(meta))
			diff := []ResourceInfo{{Name: tc.name, Reason: PendingDeletionReason}}

			result, err := DeleteResource(context.Background(), diff, clientset, tc.namespace, tc.resourceType, true)
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}

			expected := ResourceInfo{Name: tc.name + "-DELETED", Reason: PendingDeletionReason}
			if len(result) != 1 || result[0] != expected {
				t.Errorf("Expected [%v], got %v", expected, result)
			}
			if !testutils.HasVerb(clientset, "delete") {
				t.Errorf("Expected a delete call, got actions %v", testutils.ActionVerbs(clientset))
			}
			if testutils.HasVerb(clientset, "update") || testutils.HasVerb(clientset, "patch") {
				t.Errorf("Expected no update or patch call, got actions %v", testutils.ActionVerbs(clientset))
			}
		})
	}
}

// failuresCase is a stuck ConfigMap where one API call is made to misbehave.
type failuresCase struct {
	name string
	// setup adds reactors to the clientset (the object is already created)
	setup func(clientset *fake.Clientset, tc pendingDeletionCase)
	// wantEntry is the expected result entry, nil when the entry must be dropped
	wantEntry *ResourceInfo
	// wantUpdates is the number of update calls that must be attempted
	wantUpdates int
}

func TestDeleteResourceStuckPathErrors(t *testing.T) {
	tc := pendingDeletionCases()[0]
	stuckEntry := ResourceInfo{Name: tc.name, Reason: PendingDeletionReason}
	groupResource := schema.GroupResource{Resource: tc.resource}

	// failFirst makes the first call of the verb on the resource return err
	failFirst := func(clientset *fake.Clientset, verb string, err error) {
		calls := 0
		clientset.PrependReactor(verb, tc.resource, func(k8stesting.Action) (bool, runtime.Object, error) {
			calls++
			if calls > 1 {
				return false, nil, nil
			}
			return true, nil, err
		})
	}

	for _, c := range []failuresCase{
		{
			name: "read finds the object gone",
			setup: func(clientset *fake.Clientset, tc pendingDeletionCase) {
				failFirst(clientset, "get", apierrors.NewNotFound(groupResource, tc.name))
			},
			wantEntry: nil, wantUpdates: 0,
		},
		{
			name: "read fails",
			setup: func(clientset *fake.Clientset, tc pendingDeletionCase) {
				failFirst(clientset, "get", apierrors.NewForbidden(groupResource, tc.name, nil))
			},
			wantEntry: &stuckEntry, wantUpdates: 0,
		},
		{
			name: "update conflicts",
			setup: func(clientset *fake.Clientset, tc pendingDeletionCase) {
				failFirst(clientset, "update", apierrors.NewConflict(groupResource, tc.name, nil))
			},
			wantEntry: &stuckEntry, wantUpdates: 1,
		},
		{
			name: "update finds the object gone",
			setup: func(clientset *fake.Clientset, tc pendingDeletionCase) {
				failFirst(clientset, "update", apierrors.NewNotFound(groupResource, tc.name))
			},
			wantEntry: nil, wantUpdates: 1,
		},
		{
			name: "update is forbidden",
			setup: func(clientset *fake.Clientset, tc pendingDeletionCase) {
				failFirst(clientset, "update", apierrors.NewForbidden(groupResource, tc.name, nil))
			},
			wantEntry: &stuckEntry, wantUpdates: 1,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			clientset := fake.NewClientset(tc.object(testutils.StuckMeta(tc.namespace, tc.name)))
			c.setup(clientset, tc)

			result, err := DeleteResource(context.Background(), []ResourceInfo{stuckEntry}, clientset, tc.namespace, tc.resourceType, true)
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}

			switch {
			case c.wantEntry == nil && len(result) != 0:
				t.Errorf("Expected the entry to be dropped, got %v", result)
			case c.wantEntry != nil && (len(result) != 1 || result[0] != *c.wantEntry):
				t.Errorf("Expected the entry to be kept as %v, got %v", *c.wantEntry, result)
			}
			if updates := updateActions(clientset); len(updates) != c.wantUpdates {
				t.Errorf("Expected %d update calls, got actions %v", c.wantUpdates, testutils.ActionVerbs(clientset))
			}
			// the stuck path never falls back to a delete after a failed or unsuccessful read
			if testutils.HasVerb(clientset, "delete") || testutils.HasVerb(clientset, "patch") {
				t.Errorf("Expected no delete or patch call, got actions %v", testutils.ActionVerbs(clientset))
			}
			if finalizers := tc.finalizers(t, clientset, tc.namespace, tc.name); len(finalizers) != 1 {
				t.Errorf("Expected finalizers to be untouched, got %v", finalizers)
			}
		})
	}
}

func TestDeleteResourceInteractivePendingDeletion(t *testing.T) {
	tc := pendingDeletionCases()[0]
	diff := []ResourceInfo{{Name: tc.name, Reason: PendingDeletionReason}}

	t.Run("confirm", func(t *testing.T) {
		clientset := fake.NewClientset(tc.object(testutils.StuckMeta(tc.namespace, tc.name)))
		var result []ResourceInfo
		withStdin(t, "y\n", func() {
			result, _ = DeleteResource(context.Background(), diff, clientset, tc.namespace, tc.resourceType, false)
		})

		if len(result) != 1 || result[0].Name != tc.name+"-DELETED" {
			t.Errorf("Expected the entry to be marked deleted, got %v", result)
		}
		if len(updateActions(clientset)) != 1 || testutils.HasVerb(clientset, "delete") || testutils.HasVerb(clientset, "patch") {
			t.Errorf("Expected a single update call, got actions %v", testutils.ActionVerbs(clientset))
		}
		if finalizers := tc.finalizers(t, clientset, tc.namespace, tc.name); len(finalizers) != 0 {
			t.Errorf("Expected finalizers to be cleared, got %v", finalizers)
		}
	})

	t.Run("decline", func(t *testing.T) {
		clientset := fake.NewClientset(tc.object(testutils.StuckMeta(tc.namespace, tc.name)))
		var result []ResourceInfo
		// decline the removal, then decline flagging the resource as in use
		withStdin(t, "n\nn\n", func() {
			result, _ = DeleteResource(context.Background(), diff, clientset, tc.namespace, tc.resourceType, false)
		})

		if len(result) != 1 || result[0] != diff[0] {
			t.Errorf("Expected the entry to be returned unchanged, got %v", result)
		}
		if finalizers := tc.finalizers(t, clientset, tc.namespace, tc.name); len(finalizers) != 1 {
			t.Errorf("Expected finalizers to be untouched, got %v", finalizers)
		}
		assertNoMutation(t, clientset)
	})

	t.Run("decline and flag as in use", func(t *testing.T) {
		clientset := fake.NewClientset(tc.object(testutils.StuckMeta(tc.namespace, tc.name)))
		var result []ResourceInfo
		withStdin(t, "n\ny\n", func() {
			result, _ = DeleteResource(context.Background(), diff, clientset, tc.namespace, tc.resourceType, false)
		})

		if len(result) != 1 || result[0] != diff[0] {
			t.Errorf("Expected the entry to be returned unchanged, got %v", result)
		}
		cm, err := clientset.CoreV1().ConfigMaps(tc.namespace).Get(context.TODO(), tc.name, metav1.GetOptions{})
		if err != nil {
			t.Fatalf("Error getting configmap: %v", err)
		}
		if cm.Labels["kor/used"] != "true" {
			t.Errorf("Expected the configmap to be flagged as used, got labels %v", cm.Labels)
		}
		if len(cm.Finalizers) != 1 {
			t.Errorf("Expected finalizers to be untouched, got %v", cm.Finalizers)
		}
		if testutils.HasVerb(clientset, "delete") || testutils.HasVerb(clientset, "patch") {
			t.Errorf("Expected no delete or patch call, got actions %v", testutils.ActionVerbs(clientset))
		}
	})
}

func TestDeleteResourceInteractiveStopsWhenContextCancelled(t *testing.T) {
	cases := []struct {
		name  string
		input string // answers written before the prompt blocks
	}{
		{name: "at the delete prompt"},
		{name: "at the flag-as-in-use prompt", input: "n\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			diff := []ResourceInfo{{Name: "configmap-1"}, {Name: "configmap-2"}}
			clientset := fake.NewClientset(
				&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "configmap-1", Namespace: testutils.TestNamespace}},
				&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "configmap-2", Namespace: testutils.TestNamespace}},
			)

			// stdin that never delivers more than the given answers
			reader, writer, err := os.Pipe()
			if err != nil {
				t.Fatalf("Error creating pipe: %v", err)
			}
			if _, err := writer.WriteString(c.input); err != nil {
				t.Fatalf("Error writing stdin: %v", err)
			}
			original := os.Stdin
			os.Stdin = reader
			t.Cleanup(func() {
				os.Stdin = original
				_ = writer.Close()
				_ = reader.Close()
			})

			ctx, cancel := context.WithCancel(context.Background())
			type outcome struct {
				result []ResourceInfo
				err    error
			}
			done := make(chan outcome, 1)
			go func() {
				result, err := DeleteResource(ctx, diff, clientset, testutils.TestNamespace, "ConfigMap", false)
				done <- outcome{result, err}
			}()

			time.Sleep(50 * time.Millisecond) // let it block on the prompt
			cancel()

			var got outcome
			select {
			case got = <-done:
			case <-time.After(time.Second):
				t.Fatal("DeleteResource kept waiting for input after the context was cancelled")
			}
			if !errors.Is(got.err, context.Canceled) {
				t.Errorf("Expected context.Canceled, got %v", got.err)
			}
			if !reflect.DeepEqual(got.result, diff) {
				t.Errorf("Expected all entries to be left as reported, got %v", got.result)
			}
			assertNoMutation(t, clientset)
		})
	}
}
