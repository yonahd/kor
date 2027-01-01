package kor

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/kubernetes/scheme"
	clienttesting "k8s.io/client-go/testing"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

func createTestPVCs(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()
	var volumeList []corev1.Volume

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testNamespace, err)
	}

	pvc1 := CreateTestPVC(testNamespace, "test-pvc1", AppLabels, "test-sc1")
	_, err = clientset.CoreV1().PersistentVolumeClaims(testNamespace).Create(context.TODO(), pvc1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pvc", err)
	}

	pvc2 := CreateTestPVC(testNamespace, "test-pvc2", AppLabels, "test-sc1")
	_, err = clientset.CoreV1().PersistentVolumeClaims(testNamespace).Create(context.TODO(), pvc2, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pvc", err)
	}

	pvc3 := CreateTestPVC(testNamespace, "test-pvc3", UsedLabels, "test-sc1")
	_, err = clientset.CoreV1().PersistentVolumeClaims(testNamespace).Create(context.TODO(), pvc3, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pvc", err)
	}

	pvc4 := CreateTestPVC(testNamespace, "test-pvc4", UnusedLabels, "test-sc1")
	_, err = clientset.CoreV1().PersistentVolumeClaims(testNamespace).Create(context.TODO(), pvc4, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pvc", err)
	}

	testVolume := CreateTestVolume("test-volume", "test-pvc1")
	volumeList = append(volumeList, *testVolume)
	testPod := CreateTestPod(testNamespace, "test-pod", "test-sa", volumeList, AppLabels)

	ephVolume := CreateEphemeralVolumeDefinition("test-ephemeral-volume", "1Gi")
	testPodWEphemeralStorage := CreateTestPod(testNamespace, "test-pod-ephemeral-storage", "test-sa", []corev1.Volume{*ephVolume}, AppLabels)

	_, err = clientset.CoreV1().Pods(testNamespace).Create(context.TODO(), testPod, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pvc", err)
	}
	_, err = clientset.CoreV1().Pods(testNamespace).Create(context.TODO(), testPodWEphemeralStorage, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pvc", err)
	}

	return clientset
}

func TestRetrieveUsedPVCs(t *testing.T) {
	clientset := createTestPVCs(t)
	usedPVCs, err := retrieveUsedPVCs(context.Background(), clientset, testNamespace)
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	if len(usedPVCs) != 2 {
		t.Errorf("Expected 2 used PVC, got %d", len(usedPVCs))
	}

	if usedPVCs[0] != "test-pvc1" {
		t.Errorf("Expected 'test-pvc1', got %s", usedPVCs[0])
	}

	if usedPVCs[1] != "test-pod-ephemeral-storage-test-ephemeral-volume" {
		t.Errorf("Expected 'test-pod-ephemeral-storage-test-ephemeral-volume', got %s", usedPVCs[1])
	}
}

func TestProcessNamespacePVCsListError(t *testing.T) {
	for _, resource := range []string{"pods", "deployments", "statefulsets", "daemonsets", "jobs", "cronjobs"} {
		t.Run(resource, func(t *testing.T) {
			clientset := createTestPVCs(t)
			clientset.PrependReactor("list", resource, func(clienttesting.Action) (bool, runtime.Object, error) {
				return true, nil, errors.New("list failed")
			})

			unusedPVCs, err := processNamespacePVCs(clientset, testNamespace, &filters.Options{}, common.Opts{})
			if err == nil {
				t.Errorf("Expected an error, got unused PVCs %v", unusedPVCs)
			}
		})
	}
}

func createTestStatefulSetWithClaims(namespace, name string, replicas int32, claimNames ...string) *appsv1.StatefulSet {
	statefulSet := CreateTestStatefulSet(namespace, name, replicas, AppLabels)
	for _, claimName := range claimNames {
		statefulSet.Spec.VolumeClaimTemplates = append(statefulSet.Spec.VolumeClaimTemplates, corev1.PersistentVolumeClaim{
			ObjectMeta: v1.ObjectMeta{Name: claimName},
		})
	}
	return statefulSet
}

func TestProcessNamespacePVCsStatefulSetClaims(t *testing.T) {
	tests := []struct {
		name     string
		objects  []runtime.Object
		prepare  func(*testing.T, *fake.Clientset)
		expected []ResourceInfo
	}{
		{
			name: "zero replicas and unmatched names",
			objects: []runtime.Object{
				createTestStatefulSetWithClaims(testNamespace, "db", 0, "data"),
				CreateTestPVC(testNamespace, "data-db-0", AppLabels, ""),
				CreateTestPVC(testNamespace, "data-db-10", AppLabels, ""),
				CreateTestPVC(testNamespace, "data-db-x", AppLabels, ""),
				CreateTestPVC(testNamespace, "data-db-0-old", AppLabels, ""),
				CreateTestPVC(testNamespace, "data-db-", AppLabels, ""),
				CreateTestPVC(testNamespace, "data-db-01", AppLabels, ""),
				CreateTestPVC(testNamespace, "data-other-0", AppLabels, ""),
				CreateTestPVC(testNamespace, "data-db-2", UnusedLabels, ""),
			},
			expected: []ResourceInfo{
				{Name: "data-db-", Reason: "PVC is not in use"},
				{Name: "data-db-0-old", Reason: "PVC is not in use"},
				{Name: "data-db-01", Reason: "PVC is not in use"},
				{Name: "data-db-x", Reason: "PVC is not in use"},
				{Name: "data-other-0", Reason: "PVC is not in use"},
				{Name: "data-db-2", Reason: unusedLabelReason},
			},
		},
		{
			name: "after StatefulSet is deleted",
			objects: []runtime.Object{
				createTestStatefulSetWithClaims(testNamespace, "db", 0, "data"),
				CreateTestPVC(testNamespace, "data-db-0", AppLabels, ""),
			},
			prepare: func(t *testing.T, c *fake.Clientset) {
				if err := c.AppsV1().StatefulSets(testNamespace).Delete(context.Background(), "db", v1.DeleteOptions{}); err != nil {
					t.Fatalf("Error deleting StatefulSet: %v", err)
				}
			},
			expected: []ResourceInfo{
				{Name: "data-db-0", Reason: "PVC is not in use"},
			},
		},
		{
			name: "StatefulSet in another namespace",
			objects: []runtime.Object{
				createTestStatefulSetWithClaims("other-namespace", "db", 0, "data"),
				CreateTestPVC(testNamespace, "data-db-0", AppLabels, ""),
			},
			expected: []ResourceInfo{
				{Name: "data-db-0", Reason: "PVC is not in use"},
			},
		},
		{
			name: "without access to StatefulSets",
			objects: []runtime.Object{
				createTestStatefulSetWithClaims(testNamespace, "db", 0, "data"),
				CreateTestPod(testNamespace, "app-pod", "default", []corev1.Volume{*CreateTestVolume("vol", "pod-pvc")}, AppLabels),
				CreateTestPVC(testNamespace, "data-db-0", AppLabels, ""),
				CreateTestPVC(testNamespace, "pod-pvc", AppLabels, ""),
			},
			prepare: func(_ *testing.T, c *fake.Clientset) {
				c.PrependReactor("list", "statefulsets", func(clienttesting.Action) (bool, runtime.Object, error) {
					return true, nil, apierrors.NewForbidden(appsv1.Resource("statefulsets"), "", nil)
				})
			},
			expected: []ResourceInfo{
				{Name: "data-db-0", Reason: "PVC is not in use"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			objects := append([]runtime.Object{
				&corev1.Namespace{ObjectMeta: v1.ObjectMeta{Name: testNamespace}},
			}, tt.objects...)
			clientset := fake.NewClientset(objects...)
			if tt.prepare != nil {
				tt.prepare(t, clientset)
			}

			unused, err := processNamespacePVCs(clientset, testNamespace, &filters.Options{}, common.Opts{})
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}
			if !reflect.DeepEqual(unused, tt.expected) {
				t.Errorf("Expected unused PVCs %v, got %v", tt.expected, unused)
			}
		})
	}
}

func TestProcessNamespacePVCs(t *testing.T) {
	clientset := createTestPVCs(t)
	usedPVCs, err := processNamespacePVCs(clientset, testNamespace, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	if len(usedPVCs) != 2 {
		t.Errorf("Expected 2 unused PVC, got %d", len(usedPVCs))
	}

	if usedPVCs[0].Name != "test-pvc2" {
		t.Errorf("Expected 'test-pvc2', got %s", usedPVCs[0])
	}
}

func TestGetUnusedPVCsStructured(t *testing.T) {
	clientset := createTestPVCs(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedPVCs(&filters.Options{}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedPvcsStructured: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		testNamespace: {
			"Pvc": {
				"test-pvc2",
				"test-pvc4",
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

func TestFilterOwnerReferencedPVCs(t *testing.T) {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testNamespace, err)
	}

	// Create two PVCs - one owned by another resource, one standalone
	// PVC owned by another resource
	ownedPVC := CreateTestPVC(testNamespace, "owned-pvc", AppLabels, "test-sc1")
	// Add owner reference to another resource
	ownedPVC.OwnerReferences = []v1.OwnerReference{
		{
			Kind: "Application",
			Name: "test-application",
		},
	}

	// Standalone PVC
	standalonePVC := CreateTestPVC(testNamespace, "standalone-pvc", AppLabels, "test-sc1")

	_, err = clientset.CoreV1().PersistentVolumeClaims(testNamespace).Create(context.TODO(), ownedPVC, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake PVC: %v", err)
	}

	_, err = clientset.CoreV1().PersistentVolumeClaims(testNamespace).Create(context.TODO(), standalonePVC, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake PVC: %v", err)
	}

	// Test without filter - should return both
	filterOptsNoSkip := &filters.Options{IgnoreOwnerReferences: false}
	unusedWithoutFilter, err := processNamespacePVCs(clientset, testNamespace, filterOptsNoSkip, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused PVCs: %v", err)
	}

	if len(unusedWithoutFilter) != 2 {
		t.Errorf("Expected 2 unused PVC objects without filter, got %d", len(unusedWithoutFilter))
	}

	// Test with filter - should return only standalone
	filterOptsWithSkip := &filters.Options{IgnoreOwnerReferences: true}
	unusedWithFilter, err := processNamespacePVCs(clientset, testNamespace, filterOptsWithSkip, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused PVCs: %v", err)
	}

	if len(unusedWithFilter) != 1 {
		t.Errorf("Expected 1 unused PVC object with filter, got %d", len(unusedWithFilter))
	}

	if unusedWithFilter[0].Name != "standalone-pvc" {
		t.Errorf("Expected standalone-pvc to be unused, got %s", unusedWithFilter[0].Name)
	}
}

func init() {
	scheme.Scheme = runtime.NewScheme()
	_ = appsv1.AddToScheme(scheme.Scheme)
}
