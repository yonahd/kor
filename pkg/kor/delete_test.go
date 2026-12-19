package kor

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	policyv1 "k8s.io/api/policy/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	schedulingv1 "k8s.io/api/scheduling/v1"
	storagev1 "k8s.io/api/storage/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	fakedynamic "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/kubernetes"
	fake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

func TestDeleteResource(t *testing.T) {
	clientset := fake.NewClientset()

	configmap1 := CreateTestConfigmap(testNamespace, "configmap-1", AppLabels)
	_, err := clientset.CoreV1().ConfigMaps(testNamespace).Create(context.TODO(), configmap1, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake configmap: %v", err)
	}
	configmap2 := CreateTestConfigmap(testNamespace, "configmap-2", AppLabels)
	_, err = clientset.CoreV1().ConfigMaps(testNamespace).Create(context.TODO(), configmap2, metav1.CreateOptions{})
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
			deletedDiff, _ := DeleteResource(context.Background(), test.diff, clientset, testNamespace, test.resourceType, true)
			for i, deleted := range deletedDiff {
				if deleted != test.expectedDiff[i] {
					t.Errorf("Expected: %s, Got: %s", test.expectedDiff[i], deleted)
				}
			}
		})
	}
}

func TestDeleteDeleteResourceWithFinalizer(t *testing.T) {
	scheme := runtime.NewScheme()
	gvr := schema.GroupVersionResource{Group: "testgroup", Version: "v1", Resource: "TestResource"}
	testResource := CreateTestUnstructered(gvr.Resource, gvr.GroupVersion().String(), testNamespace, "test-resource")
	testResouceInfo := ResourceInfo{Name: testResource.GetName()}
	dynamicClient := fakedynamic.NewSimpleDynamicClient(scheme, testResource)

	_, err := dynamicClient.Resource(gvr).
		Namespace(testNamespace).
		Create(context.TODO(), testResource, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating test resource: %v", err)
	}

	_, err = dynamicClient.
		Resource(gvr).
		Namespace(testNamespace).
		Patch(context.TODO(), "test-resource", types.MergePatchType,
			[]byte(`{"metadata":{"finalizers":["finalizer1", "finalizer2", "finalizer3"]}}`),
			metav1.PatchOptions{})

	if err != nil {
		t.Fatalf("Error patching test resource: %v", err)
	}

	tests := []struct {
		name          string
		diff          []ResourceInfo
		resourceType  string
		expectedDiff  []string
		expectedError bool
	}{
		{
			name:          "Test deletion confirmation",
			diff:          []ResourceInfo{testResouceInfo},
			expectedDiff:  []string{testResource.GetName() + "-DELETED"},
			expectedError: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			deletedDiff, _ := DeleteResourceWithFinalizer(context.Background(), test.diff, dynamicClient, testNamespace, gvr, true)

			for i, deleted := range deletedDiff {
				if deleted.Name != test.expectedDiff[i] {
					t.Errorf("Expected: %s, Got: %s", test.expectedDiff[i], deleted)
					resource, err := dynamicClient.Resource(gvr).
						Namespace(testNamespace).
						Get(context.TODO(), deleted.Name, metav1.GetOptions{})
					if err != nil {
						t.Error(err)
					}
					if resource.GetFinalizers() != nil {
						t.Error("Finalizers not patched")
					}
				}
			}

		})
	}
}

func TestFlagDynamicResource(t *testing.T) {
	scheme := runtime.NewScheme()
	gvr := schema.GroupVersionResource{Group: "testgroup", Version: "v1", Resource: "TestResource"}
	testResource := CreateTestUnstructered(gvr.Resource, gvr.GroupVersion().String(), testNamespace, "test-resource")
	testResourceWithLabel := CreateTestUnstructered(gvr.Resource, gvr.GroupVersion().String(), testNamespace, "test-resource-with-label")
	dynamicClient := fakedynamic.NewSimpleDynamicClient(scheme, testResource, testResourceWithLabel)
	testResourceWithLabel.SetLabels(map[string]string{
		"test": "true",
	})

	_, err := dynamicClient.Resource(gvr).
		Namespace(testNamespace).
		Create(context.TODO(), testResource, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating test resource: %v", err)
	}
	_, err = dynamicClient.Resource(gvr).
		Namespace(testNamespace).
		Create(context.TODO(), testResourceWithLabel, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating test resource with finalizers: %v", err)
	}

	tests := []struct {
		name          string
		gvr           schema.GroupVersionResource
		resourceName  string
		labels        bool
		expectedError bool
	}{
		{
			name:          "Test flagging dynamic resource",
			resourceName:  "test-resource",
			labels:        false,
			expectedError: false,
		},
		{
			name:          "Test flagging dynamic resource with labels",
			resourceName:  "test-resource-with-label",
			labels:        true,
			expectedError: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := FlagDynamicResource(context.Background(), dynamicClient, testNamespace, gvr, test.resourceName)

			if (err != nil) != test.expectedError {
				t.Errorf("Expected error: %v, Got: %v", test.expectedError, err)
			}
			resource, err := dynamicClient.Resource(gvr).
				Namespace(testNamespace).
				Get(context.TODO(), test.resourceName, metav1.GetOptions{})
			if err != nil {
				t.Error(err)
			}
			if resource.GetLabels()["kor/used"] != "true" {
				t.Errorf("Expected resource flagged as used, Got: %v", resource.GetLabels()["kor/used"])
			}
			if test.labels == true && resource.GetLabels()["test"] != "true" {
				t.Errorf("Resource Lost his labels")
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
				cm := CreateTestConfigmap(testNamespace, "configmap-1", AppLabels)
				_, err := clientset.CoreV1().ConfigMaps(testNamespace).Create(context.TODO(), cm, metav1.CreateOptions{})
				return cm.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.CoreV1().ConfigMaps(testNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "Secret",
			create: func(clientset kubernetes.Interface) (string, error) {
				secret := CreateTestSecret(testNamespace, "secret-1", AppLabels)
				_, err := clientset.CoreV1().Secrets(testNamespace).Create(context.TODO(), secret, metav1.CreateOptions{})
				return secret.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.CoreV1().Secrets(testNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "Service",
			create: func(clientset kubernetes.Interface) (string, error) {
				service := CreateTestService(testNamespace, "service-1")
				_, err := clientset.CoreV1().Services(testNamespace).Create(context.TODO(), service, metav1.CreateOptions{})
				return service.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.CoreV1().Services(testNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "Deployment",
			create: func(clientset kubernetes.Interface) (string, error) {
				deployment := CreateTestDeployment(testNamespace, "deployment-1", 1, AppLabels)
				_, err := clientset.AppsV1().Deployments(testNamespace).Create(context.TODO(), deployment, metav1.CreateOptions{})
				return deployment.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.AppsV1().Deployments(testNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "HPA",
			create: func(clientset kubernetes.Interface) (string, error) {
				hpa := &autoscalingv2.HorizontalPodAutoscaler{
					ObjectMeta: metav1.ObjectMeta{Namespace: testNamespace, Name: "hpa-1"},
				}
				_, err := clientset.AutoscalingV2().HorizontalPodAutoscalers(testNamespace).Create(context.TODO(), hpa, metav1.CreateOptions{})
				return hpa.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.AutoscalingV2().HorizontalPodAutoscalers(testNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "Ingress",
			create: func(clientset kubernetes.Interface) (string, error) {
				ingress := CreateTestIngress(testNamespace, "ingress-1", "service-1", "", AppLabels)
				_, err := clientset.NetworkingV1().Ingresses(testNamespace).Create(context.TODO(), ingress, metav1.CreateOptions{})
				return ingress.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.NetworkingV1().Ingresses(testNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "PDB",
			create: func(clientset kubernetes.Interface) (string, error) {
				pdb := &policyv1.PodDisruptionBudget{
					ObjectMeta: metav1.ObjectMeta{Namespace: testNamespace, Name: "pdb-1"},
				}
				_, err := clientset.PolicyV1().PodDisruptionBudgets(testNamespace).Create(context.TODO(), pdb, metav1.CreateOptions{})
				return pdb.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.PolicyV1().PodDisruptionBudgets(testNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "Role",
			create: func(clientset kubernetes.Interface) (string, error) {
				role := CreateTestRole(testNamespace, "role-1", AppLabels)
				_, err := clientset.RbacV1().Roles(testNamespace).Create(context.TODO(), role, metav1.CreateOptions{})
				return role.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.RbacV1().Roles(testNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "ClusterRole",
			create: func(clientset kubernetes.Interface) (string, error) {
				role := CreateTestClusterRole("cluster-role-1", AppLabels)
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
				binding := CreateTestClusterRoleBinding(testNamespace, "cluster-role-binding-1", "service-account-1")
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
				pvc := CreateTestPvc(testNamespace, "pvc-1", AppLabels, "standard")
				_, err := clientset.CoreV1().PersistentVolumeClaims(testNamespace).Create(context.TODO(), pvc, metav1.CreateOptions{})
				return pvc.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.CoreV1().PersistentVolumeClaims(testNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "StatefulSet",
			create: func(clientset kubernetes.Interface) (string, error) {
				ss := CreateTestStatefulSet(testNamespace, "statefulset-1", 1, AppLabels)
				_, err := clientset.AppsV1().StatefulSets(testNamespace).Create(context.TODO(), ss, metav1.CreateOptions{})
				return ss.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.AppsV1().StatefulSets(testNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "ServiceAccount",
			create: func(clientset kubernetes.Interface) (string, error) {
				sa := CreateTestServiceAccount(testNamespace, "service-account-1", AppLabels)
				_, err := clientset.CoreV1().ServiceAccounts(testNamespace).Create(context.TODO(), sa, metav1.CreateOptions{})
				return sa.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.CoreV1().ServiceAccounts(testNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "PV",
			create: func(clientset kubernetes.Interface) (string, error) {
				pv := CreateTestPv("pv-1", "Bound", AppLabels, "standard")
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
				pod := CreateTestPod(testNamespace, "pod-1", "", nil, AppLabels)
				_, err := clientset.CoreV1().Pods(testNamespace).Create(context.TODO(), pod, metav1.CreateOptions{})
				return pod.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.CoreV1().Pods(testNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "Job",
			create: func(clientset kubernetes.Interface) (string, error) {
				job := CreateTestJob(testNamespace, "job-1", &batchv1.JobStatus{}, AppLabels)
				_, err := clientset.BatchV1().Jobs(testNamespace).Create(context.TODO(), job, metav1.CreateOptions{})
				return job.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.BatchV1().Jobs(testNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "ReplicaSet",
			create: func(clientset kubernetes.Interface) (string, error) {
				replicas := int32(1)
				rs := CreateTestReplicaSet(testNamespace, "replicaset-1", &replicas, &appsv1.ReplicaSetStatus{})
				_, err := clientset.AppsV1().ReplicaSets(testNamespace).Create(context.TODO(), rs, metav1.CreateOptions{})
				return rs.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.AppsV1().ReplicaSets(testNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "DaemonSet",
			create: func(clientset kubernetes.Interface) (string, error) {
				ds := CreateTestDaemonSet(testNamespace, "daemonset-1", AppLabels, &appsv1.DaemonSetStatus{})
				_, err := clientset.AppsV1().DaemonSets(testNamespace).Create(context.TODO(), ds, metav1.CreateOptions{})
				return ds.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.AppsV1().DaemonSets(testNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "StorageClass",
			create: func(clientset kubernetes.Interface) (string, error) {
				sc := CreateTestStorageClass("storage-class-1", "kubernetes.io/no-provisioner")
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
				np := CreateTestNetworkPolicy("network-policy-1", testNamespace, AppLabels, metav1.LabelSelector{}, nil, nil)
				_, err := clientset.NetworkingV1().NetworkPolicies(testNamespace).Create(context.TODO(), np, metav1.CreateOptions{})
				return np.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.NetworkingV1().NetworkPolicies(testNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "RoleBinding",
			create: func(clientset kubernetes.Interface) (string, error) {
				rb := CreateTestRoleBinding(testNamespace, "role-binding-1", "service-account-1", CreateTestRoleRef("role-1"))
				_, err := clientset.RbacV1().RoleBindings(testNamespace).Create(context.TODO(), rb, metav1.CreateOptions{})
				return rb.Name, err
			},
			exists: func(clientset kubernetes.Interface, name string) bool {
				_, err := clientset.RbacV1().RoleBindings(testNamespace).Get(context.TODO(), name, metav1.GetOptions{})
				return err == nil
			},
		},
		{
			name: "VolumeAttachment",
			create: func(clientset kubernetes.Interface) (string, error) {
				va := CreateTestVolumeAttachment("volume-attachment-1", "test-attacher", "test-node", "pv-1")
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
				pc := CreateTestPriorityClass("priority-class-1", 100)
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
			if err := deleteFunc(clientset, testNamespace, name); err != nil {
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
	deletedDiff, err := DeleteResource(context.Background(), diff, clientset, testNamespace, "UnsupportedType", true)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if len(deletedDiff) != 0 {
		t.Errorf("Expected no resources deleted, got %v", deletedDiff)
	}
}

func TestGetResource(t *testing.T) {
	clientset := fake.NewClientset()
	_, err := clientset.CoreV1().ConfigMaps(testNamespace).Create(context.TODO(), CreateTestConfigmap(testNamespace, "configmap-1", AppLabels), metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake configmap: %v", err)
	}

	resource, err := getResource(context.Background(), clientset, testNamespace, "ConfigMap", "configmap-1")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if _, ok := resource.(*corev1.ConfigMap); !ok {
		t.Errorf("Expected *corev1.ConfigMap, got %T", resource)
	}

	_, err = getResource(context.Background(), clientset, testNamespace, "UnsupportedType", "configmap-1")
	if err == nil {
		t.Error("Expected error for unsupported resource type")
	}

	_, err = getResource(context.Background(), clientset, testNamespace, "ConfigMap", "missing")
	if err == nil {
		t.Error("Expected error for missing resource")
	}
}

func TestFlagResource(t *testing.T) {
	clientset := fake.NewClientset()
	_, err := clientset.CoreV1().ConfigMaps(testNamespace).Create(context.TODO(), CreateTestConfigmap(testNamespace, "configmap-1", AppLabels), metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake configmap: %v", err)
	}

	err = FlagResource(context.Background(), clientset, testNamespace, "ConfigMap", "configmap-1")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	cm, err := clientset.CoreV1().ConfigMaps(testNamespace).Get(context.TODO(), "configmap-1", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("Error getting configmap: %v", err)
	}
	if cm.Labels["kor/used"] != "true" {
		t.Errorf("Expected configmap flagged as used, got labels %v", cm.Labels)
	}

	err = FlagResource(context.Background(), clientset, testNamespace, "UnsupportedType", "configmap-1")
	if err == nil {
		t.Error("Expected error for unsupported resource type")
	}
}

func TestUpdateResource(t *testing.T) {
	clientset := fake.NewClientset()
	_, err := clientset.CoreV1().ConfigMaps(testNamespace).Create(context.TODO(), CreateTestConfigmap(testNamespace, "configmap-1", AppLabels), metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake configmap: %v", err)
	}

	resource, err := getResource(context.Background(), clientset, testNamespace, "ConfigMap", "configmap-1")
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	cm := resource.(*corev1.ConfigMap)
	cm.Data = map[string]string{"updated": "true"}

	updated, err := updateResource(context.Background(), clientset, testNamespace, "ConfigMap", cm)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if updatedData := updated.(*corev1.ConfigMap).Data["updated"]; updatedData != "true" {
		t.Errorf("Expected updated data, got %v", updatedData)
	}

	_, err = updateResource(context.Background(), clientset, testNamespace, "UnsupportedType", cm)
	if err == nil {
		t.Error("Expected error for unsupported resource type")
	}
}

func TestDeletableTypesAreSupportedEverywhere(t *testing.T) {
	// Every type DeleteResource can delete must also be readable by getResource,
	// which FlagResource uses when the user declines a deletion, and patchable,
	// otherwise a stuck object of that type could not have its finalizers cleared.
	clientset := fake.NewClientset()
	for resourceType := range DeleteResourceCmd(context.Background()) {
		if _, exists := patchResourceCmd(context.Background())[resourceType]; !exists {
			t.Errorf("patchResourceCmd has no entry for %s", resourceType)
		}
		if _, err := getResource(context.Background(), clientset, testNamespace, resourceType, "missing"); !apierrors.IsNotFound(err) {
			t.Errorf("Expected a not found error from getResource for %s, got %v", resourceType, err)
		}
		if err := clearFinalizers(context.Background(), clientset, testNamespace, resourceType, "missing", ""); !apierrors.IsNotFound(err) {
			t.Errorf("Expected a not found error from clearFinalizers for %s, got %v", resourceType, err)
		}
	}
	if len(patchResourceCmd(context.Background())) != len(DeleteResourceCmd(context.Background())) {
		t.Errorf("Expected patchResourceCmd and DeleteResourceCmd to cover the same types")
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
			resourceType: "HPA", namespace: testNamespace, name: "hpa-1",
			object: &autoscalingv2.HorizontalPodAutoscaler{ObjectMeta: meta(testNamespace, "hpa-1")},
			labels: func(c kubernetes.Interface, namespace, name string) (map[string]string, error) {
				obj, err := c.AutoscalingV2().HorizontalPodAutoscalers(namespace).Get(context.TODO(), name, metav1.GetOptions{})
				if err != nil {
					return nil, err
				}
				return obj.Labels, nil
			},
		},
		{
			resourceType: "PDB", namespace: testNamespace, name: "pdb-1",
			object: &policyv1.PodDisruptionBudget{ObjectMeta: meta(testNamespace, "pdb-1")},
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

func TestProcessNetworkPoliciesWithDeleteReturnsDeletedEntries(t *testing.T) {
	netpol := &networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{
		Name: "unused-netpol", Namespace: testNamespace, Labels: UnusedLabels,
	}}
	clientset := fake.NewClientset(netpol)
	opts := common.Opts{DeleteFlag: true, NoInteractive: true}

	diff, err := processNamespaceNetworkPolicies(clientset, testNamespace, &filters.Options{}, opts)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	expected := ResourceInfo{Name: "unused-netpol-DELETED", Reason: unusedLabelReason}
	if len(diff) != 1 || diff[0] != expected {
		t.Errorf("Expected [%v], got %v", expected, diff)
	}
	if _, err := clientset.NetworkingV1().NetworkPolicies(testNamespace).Get(context.TODO(), "unused-netpol", metav1.GetOptions{}); !apierrors.IsNotFound(err) {
		t.Errorf("Expected the network policy to be deleted, got %v", err)
	}
}

const stuckResourceVersion = "42"

// stuckMeta returns object metadata of a resource that is stuck in deletion on finalizers.
func stuckMeta(namespace, name string) metav1.ObjectMeta {
	return metav1.ObjectMeta{
		Name:              name,
		Namespace:         namespace,
		ResourceVersion:   stuckResourceVersion,
		UID:               types.UID("uid-" + name),
		Finalizers:        []string{"example.com/finalizer"},
		DeletionTimestamp: &metav1.Time{Time: time.Now()},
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

func actionVerbs(clientset *fake.Clientset) []string {
	var verbs []string
	for _, action := range clientset.Actions() {
		if action.GetVerb() != "get" {
			verbs = append(verbs, action.GetVerb())
		}
	}
	return verbs
}

func hasVerb(clientset *fake.Clientset, verb string) bool {
	for _, action := range clientset.Actions() {
		if action.GetVerb() == verb {
			return true
		}
	}
	return false
}

// patchActions returns the recorded patch calls.
func patchActions(clientset *fake.Clientset) []k8stesting.PatchAction {
	var patches []k8stesting.PatchAction
	for _, action := range clientset.Actions() {
		if patch, ok := action.(k8stesting.PatchAction); ok {
			patches = append(patches, patch)
		}
	}
	return patches
}

func assertNoMutation(t *testing.T, clientset *fake.Clientset) {
	t.Helper()
	for _, verb := range []string{"delete", "update", "patch"} {
		if hasVerb(clientset, verb) {
			t.Errorf("Expected no %s call, got actions %v", verb, actionVerbs(clientset))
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
			resourceType: "ConfigMap", resource: "configmaps", namespace: testNamespace, name: "stuck-configmap",
			object: func(meta metav1.ObjectMeta) runtime.Object { return &corev1.ConfigMap{ObjectMeta: meta} },
			finalizers: func(t *testing.T, c kubernetes.Interface, namespace, name string) []string {
				obj, err := c.CoreV1().ConfigMaps(namespace).Get(context.TODO(), name, metav1.GetOptions{})
				return mustGet(t, obj, err)
			},
		},
		{
			// namespaced, apps client
			resourceType: "Deployment", resource: "deployments", namespace: testNamespace, name: "stuck-deployment",
			object: func(meta metav1.ObjectMeta) runtime.Object { return &appsv1.Deployment{ObjectMeta: meta} },
			finalizers: func(t *testing.T, c kubernetes.Interface, namespace, name string) []string {
				obj, err := c.AppsV1().Deployments(namespace).Get(context.TODO(), name, metav1.GetOptions{})
				return mustGet(t, obj, err)
			},
		},
		{
			// namespaced, the collector lists autoscaling/v2
			resourceType: "HPA", resource: "horizontalpodautoscalers", namespace: testNamespace, name: "stuck-hpa",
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
			resourceType: "PDB", resource: "poddisruptionbudgets", namespace: testNamespace, name: "stuck-pdb",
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
			clientset := fake.NewClientset(tc.object(stuckMeta(tc.namespace, tc.name)))
			diff := []ResourceInfo{{Name: tc.name, Reason: pendingDeletionReason}}

			result, err := DeleteResource(context.Background(), diff, clientset, tc.namespace, tc.resourceType, true)
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}

			expected := ResourceInfo{Name: tc.name + "-DELETED", Reason: pendingDeletionReason}
			if len(result) != 1 || result[0] != expected {
				t.Errorf("Expected [%v], got %v", expected, result)
			}
			if finalizers := tc.finalizers(t, clientset, tc.namespace, tc.name); len(finalizers) != 0 {
				t.Errorf("Expected finalizers to be cleared, got %v", finalizers)
			}

			// exactly one patch, on the right resource, namespace and name
			patches := patchActions(clientset)
			if len(patches) != 1 {
				t.Fatalf("Expected exactly one patch call, got actions %v", actionVerbs(clientset))
			}
			patch := patches[0]
			if patch.GetResource().Resource != tc.resource || patch.GetNamespace() != tc.namespace || patch.GetName() != tc.name {
				t.Errorf("Expected patch of %s %q in namespace %q, got %s %q in namespace %q",
					tc.resource, tc.name, tc.namespace, patch.GetResource().Resource, patch.GetName(), patch.GetNamespace())
			}
			if patch.GetPatchType() != types.MergePatchType {
				t.Errorf("Expected a merge patch, got %s", patch.GetPatchType())
			}
			var body map[string]map[string]any
			if err := json.Unmarshal(patch.GetPatch(), &body); err != nil {
				t.Fatalf("Error decoding patch %s: %v", patch.GetPatch(), err)
			}
			value, found := body["metadata"]["finalizers"]
			if len(body) != 1 || len(body["metadata"]) != 2 || !found || value != nil || body["metadata"]["resourceVersion"] != stuckResourceVersion {
				t.Errorf("Expected a metadata-only patch with null finalizers and resourceVersion %s, got %s", stuckResourceVersion, patch.GetPatch())
			}

			if hasVerb(clientset, "delete") || hasVerb(clientset, "update") {
				t.Errorf("Expected no delete or update call, got actions %v", actionVerbs(clientset))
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
			if !hasVerb(clientset, "delete") {
				t.Errorf("Expected a delete call, got actions %v", actionVerbs(clientset))
			}
			if hasVerb(clientset, "update") || hasVerb(clientset, "patch") {
				t.Errorf("Expected no update or patch call, got actions %v", actionVerbs(clientset))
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
			diff := []ResourceInfo{{Name: tc.name, Reason: pendingDeletionReason}}

			result, err := DeleteResource(context.Background(), diff, clientset, tc.namespace, tc.resourceType, true)
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}

			expected := ResourceInfo{Name: tc.name + "-DELETED", Reason: pendingDeletionReason}
			if len(result) != 1 || result[0] != expected {
				t.Errorf("Expected [%v], got %v", expected, result)
			}
			if !hasVerb(clientset, "delete") {
				t.Errorf("Expected a delete call, got actions %v", actionVerbs(clientset))
			}
			if hasVerb(clientset, "update") || hasVerb(clientset, "patch") {
				t.Errorf("Expected no update or patch call, got actions %v", actionVerbs(clientset))
			}
		})
	}
}

func TestProcessNamespaceJobsWithPendingDeletionReasonButNotTerminating(t *testing.T) {
	// A suspended Job reports its condition message as the reason.
	job := CreateTestJob(testNamespace, "suspended-job", &batchv1.JobStatus{
		Conditions: []batchv1.JobCondition{{Type: batchv1.JobSuspended, Message: pendingDeletionReason}},
	}, AppLabels)
	job.Finalizers = []string{"example.com/finalizer"}
	clientset := fake.NewClientset(job)

	diff, err := processNamespaceJobs(clientset, testNamespace, &filters.Options{}, common.Opts{DeleteFlag: true, NoInteractive: true})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	expected := ResourceInfo{Name: "suspended-job-DELETED", Reason: pendingDeletionReason}
	if len(diff) != 1 || diff[0] != expected {
		t.Errorf("Expected [%v], got %v", expected, diff)
	}
	if !hasVerb(clientset, "delete") {
		t.Errorf("Expected a delete call, got actions %v", actionVerbs(clientset))
	}
	if hasVerb(clientset, "update") || hasVerb(clientset, "patch") {
		t.Errorf("Expected no update or patch call, got actions %v", actionVerbs(clientset))
	}
}

// failuresCase is a stuck ConfigMap where one API call is made to misbehave.
type failuresCase struct {
	name string
	// setup adds reactors to the clientset (the object is already created)
	setup func(clientset *fake.Clientset, tc pendingDeletionCase)
	// wantEntry is the expected result entry, nil when the entry must be dropped
	wantEntry *ResourceInfo
	// wantFinalizers reports whether the original object must still have its finalizer
	wantFinalizers bool
}

func TestDeleteResourceStuckPathErrors(t *testing.T) {
	tc := pendingDeletionCases()[0]
	stuckEntry := ResourceInfo{Name: tc.name, Reason: pendingDeletionReason}
	groupResource := schema.GroupResource{Resource: tc.resource}

	// nthGet makes the nth get of the resource return what fn returns
	nthGet := func(clientset *fake.Clientset, n int, fn func() (runtime.Object, error)) {
		calls := 0
		clientset.PrependReactor("get", tc.resource, func(k8stesting.Action) (bool, runtime.Object, error) {
			calls++
			if calls != n {
				return false, nil, nil
			}
			obj, err := fn()
			return true, obj, err
		})
	}

	for _, c := range []failuresCase{
		{
			name: "first read finds the object gone",
			setup: func(clientset *fake.Clientset, tc pendingDeletionCase) {
				nthGet(clientset, 1, func() (runtime.Object, error) { return nil, apierrors.NewNotFound(groupResource, tc.name) })
			},
			wantEntry: nil, wantFinalizers: true,
		},
		{
			name: "first read fails",
			setup: func(clientset *fake.Clientset, tc pendingDeletionCase) {
				nthGet(clientset, 1, func() (runtime.Object, error) { return nil, apierrors.NewForbidden(groupResource, tc.name, nil) })
			},
			wantEntry: &stuckEntry, wantFinalizers: true,
		},
		{
			name: "second read finds the object gone",
			setup: func(clientset *fake.Clientset, tc pendingDeletionCase) {
				nthGet(clientset, 2, func() (runtime.Object, error) { return nil, apierrors.NewNotFound(groupResource, tc.name) })
			},
			wantEntry: nil, wantFinalizers: true,
		},
		{
			name: "second read fails",
			setup: func(clientset *fake.Clientset, tc pendingDeletionCase) {
				nthGet(clientset, 2, func() (runtime.Object, error) { return nil, apierrors.NewServiceUnavailable("down") })
			},
			wantEntry: &stuckEntry, wantFinalizers: true,
		},
		{
			name: "patch conflicts",
			setup: func(clientset *fake.Clientset, tc pendingDeletionCase) {
				clientset.PrependReactor("patch", tc.resource, func(k8stesting.Action) (bool, runtime.Object, error) {
					return true, nil, apierrors.NewConflict(groupResource, tc.name, nil)
				})
			},
			wantEntry: &stuckEntry, wantFinalizers: true,
		},
		{
			name: "patch finds the object gone",
			setup: func(clientset *fake.Clientset, tc pendingDeletionCase) {
				clientset.PrependReactor("patch", tc.resource, func(k8stesting.Action) (bool, runtime.Object, error) {
					return true, nil, apierrors.NewNotFound(groupResource, tc.name)
				})
			},
			wantEntry: nil, wantFinalizers: true,
		},
		{
			name: "patch is forbidden",
			setup: func(clientset *fake.Clientset, tc pendingDeletionCase) {
				clientset.PrependReactor("patch", tc.resource, func(k8stesting.Action) (bool, runtime.Object, error) {
					return true, nil, apierrors.NewForbidden(groupResource, tc.name, nil)
				})
			},
			wantEntry: &stuckEntry, wantFinalizers: true,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			clientset := fake.NewClientset(tc.object(stuckMeta(tc.namespace, tc.name)))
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
			if finalizers := tc.finalizers(t, clientset, tc.namespace, tc.name); c.wantFinalizers && len(finalizers) != 1 {
				t.Errorf("Expected finalizers to be untouched, got %v", finalizers)
			}
			// the stuck path never falls back to a delete after a failed or unsuccessful read
			if hasVerb(clientset, "delete") {
				t.Errorf("Expected no delete call, got actions %v", actionVerbs(clientset))
			}
		})
	}
}

func TestDeleteResourceRefusesToPatchWithoutResourceVersion(t *testing.T) {
	tc := pendingDeletionCases()[0]
	meta := stuckMeta(tc.namespace, tc.name)
	meta.ResourceVersion = ""
	clientset := fake.NewClientset(tc.object(meta))
	entry := ResourceInfo{Name: tc.name, Reason: pendingDeletionReason}

	result, err := DeleteResource(context.Background(), []ResourceInfo{entry}, clientset, tc.namespace, tc.resourceType, true)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if len(result) != 1 || result[0] != entry {
		t.Errorf("Expected the entry to be kept unchanged, got %v", result)
	}
	assertNoMutation(t, clientset)
}

func TestDeleteResourceDoesNotClearFinalizersOfReplacementObject(t *testing.T) {
	// The replacement is also terminating with finalizers, but it is not the
	// object the user was asked about. Its patch must never be sent.
	tc := pendingDeletionCases()[0]
	clientset := fake.NewClientset(tc.object(stuckMeta(tc.namespace, tc.name)))
	original := stuckMeta(tc.namespace, tc.name)
	reads := 0
	clientset.PrependReactor("get", tc.resource, func(k8stesting.Action) (bool, runtime.Object, error) {
		reads++
		if reads == 1 {
			return false, nil, nil
		}
		replacement := original
		replacement.UID = "replacement-uid"
		return true, tc.object(replacement), nil
	})
	entry := ResourceInfo{Name: tc.name, Reason: pendingDeletionReason}

	result, err := DeleteResource(context.Background(), []ResourceInfo{entry}, clientset, tc.namespace, tc.resourceType, true)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if len(result) != 1 || result[0] != entry {
		t.Errorf("Expected the entry to be kept unchanged, got %v", result)
	}
	if len(patchActions(clientset)) != 0 {
		t.Errorf("Expected no patch call, got actions %v", actionVerbs(clientset))
	}
	if reads != 2 {
		t.Errorf("Expected two reads, got %d", reads)
	}
}

func TestDeleteResourcePatchesWithTheLatestResourceVersion(t *testing.T) {
	// The object changes between the first read and the read right before the
	// patch. The patch must carry the version of the second read.
	tc := pendingDeletionCases()[0]
	clientset := fake.NewClientset(tc.object(stuckMeta(tc.namespace, tc.name)))
	reads := 0
	clientset.PrependReactor("get", tc.resource, func(k8stesting.Action) (bool, runtime.Object, error) {
		reads++
		if reads == 1 {
			return false, nil, nil
		}
		updated := stuckMeta(tc.namespace, tc.name)
		updated.ResourceVersion = "43"
		return true, tc.object(updated), nil
	})
	entry := ResourceInfo{Name: tc.name, Reason: pendingDeletionReason}

	result, err := DeleteResource(context.Background(), []ResourceInfo{entry}, clientset, tc.namespace, tc.resourceType, true)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if len(result) != 1 || result[0].Name != tc.name+"-DELETED" {
		t.Errorf("Expected the entry to be marked deleted, got %v", result)
	}

	patches := patchActions(clientset)
	if len(patches) != 1 {
		t.Fatalf("Expected exactly one patch call, got actions %v", actionVerbs(clientset))
	}
	var body map[string]map[string]any
	if err := json.Unmarshal(patches[0].GetPatch(), &body); err != nil {
		t.Fatalf("Error decoding patch %s: %v", patches[0].GetPatch(), err)
	}
	if body["metadata"]["resourceVersion"] != "43" {
		t.Errorf("Expected the patch to carry resourceVersion 43, got %s", patches[0].GetPatch())
	}
}

func TestClearFinalizersRequiresTheSameObject(t *testing.T) {
	tc := pendingDeletionCases()[0]
	clientset := fake.NewClientset(tc.object(stuckMeta(tc.namespace, tc.name)))

	err := clearFinalizers(context.Background(), clientset, tc.namespace, tc.resourceType, tc.name, "another-uid")
	if !errors.Is(err, errObjectReplaced) {
		t.Errorf("Expected errObjectReplaced, got %v", err)
	}
	assertNoMutation(t, clientset)

	if err := clearFinalizers(context.Background(), clientset, tc.namespace, tc.resourceType, tc.name, "uid-"+types.UID(tc.name)); err != nil {
		t.Errorf("Expected no error for the same object, got %v", err)
	}
}

func TestClearFinalizersRefusesObjectsThatAreNotPendingDeletion(t *testing.T) {
	tc := pendingDeletionCases()[0]
	meta := metav1.ObjectMeta{Name: tc.name, Namespace: tc.namespace, Finalizers: []string{"example.com/finalizer"}}
	clientset := fake.NewClientset(tc.object(meta))

	err := clearFinalizers(context.Background(), clientset, tc.namespace, tc.resourceType, tc.name, "")
	if !errors.Is(err, errNotPendingDeletion) {
		t.Errorf("Expected errNotPendingDeletion, got %v", err)
	}
	assertNoMutation(t, clientset)
}

func TestDeleteResourceInteractivePendingDeletion(t *testing.T) {
	tc := pendingDeletionCases()[0]
	diff := []ResourceInfo{{Name: tc.name, Reason: pendingDeletionReason}}

	t.Run("confirm", func(t *testing.T) {
		clientset := fake.NewClientset(tc.object(stuckMeta(tc.namespace, tc.name)))
		var result []ResourceInfo
		withStdin(t, "y\n", func() {
			result, _ = DeleteResource(context.Background(), diff, clientset, tc.namespace, tc.resourceType, false)
		})

		if len(result) != 1 || result[0].Name != tc.name+"-DELETED" {
			t.Errorf("Expected the entry to be marked deleted, got %v", result)
		}
		if finalizers := tc.finalizers(t, clientset, tc.namespace, tc.name); len(finalizers) != 0 {
			t.Errorf("Expected finalizers to be cleared, got %v", finalizers)
		}
	})

	t.Run("decline", func(t *testing.T) {
		clientset := fake.NewClientset(tc.object(stuckMeta(tc.namespace, tc.name)))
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
		clientset := fake.NewClientset(tc.object(stuckMeta(tc.namespace, tc.name)))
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
		if hasVerb(clientset, "delete") || hasVerb(clientset, "patch") {
			t.Errorf("Expected no delete or patch call, got actions %v", actionVerbs(clientset))
		}
	})
}

func TestProcessWithDeleteClearsFinalizersOfPendingDeletion(t *testing.T) {
	clientset := fake.NewClientset(&appsv1.Deployment{ObjectMeta: stuckMeta(testNamespace, "stuck-deployment")})
	opts := common.Opts{DeleteFlag: true, NoInteractive: true}

	diff, err := processNamespaceDeployments(clientset, testNamespace, &filters.Options{}, opts)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	expected := ResourceInfo{Name: "stuck-deployment-DELETED", Reason: pendingDeletionReason}
	if len(diff) != 1 || diff[0] != expected {
		t.Errorf("Expected [%v], got %v", expected, diff)
	}
	deployment, err := clientset.AppsV1().Deployments(testNamespace).Get(context.TODO(), "stuck-deployment", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("Error getting deployment: %v", err)
	}
	if len(deployment.Finalizers) != 0 {
		t.Errorf("Expected finalizers to be cleared, got %v", deployment.Finalizers)
	}
	if hasVerb(clientset, "delete") {
		t.Errorf("Expected no delete call, got actions %v", actionVerbs(clientset))
	}
}
