package resources

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/kubernetes/scheme"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/testutils"
)

func createTestServiceAccounts(t *testing.T) *fake.Clientset {

	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testutils.TestNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testutils.TestNamespace, err)
	}

	sa1 := testutils.CreateTestServiceAccount(testutils.TestNamespace, "test-sa1", testutils.AppLabels)
	_, err = clientset.CoreV1().ServiceAccounts(testutils.TestNamespace).Create(context.TODO(), sa1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ServiceAccount", err)
	}

	sa2 := testutils.CreateTestServiceAccount(testutils.TestNamespace, "test-sa2", testutils.AppLabels)
	_, err = clientset.CoreV1().ServiceAccounts(testutils.TestNamespace).Create(context.TODO(), sa2, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ServiceAccount", err)
	}

	sa3 := testutils.CreateTestServiceAccount(testutils.TestNamespace, "test-sa3", testutils.UsedLabels)
	_, err = clientset.CoreV1().ServiceAccounts(testutils.TestNamespace).Create(context.TODO(), sa3, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ServiceAccount", err)
	}

	sa4 := testutils.CreateTestServiceAccount(testutils.TestNamespace, "test-sa4", testutils.UnusedLabels)
	_, err = clientset.CoreV1().ServiceAccounts(testutils.TestNamespace).Create(context.TODO(), sa4, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ServiceAccount", err)
	}

	return clientset
}
func TestGetServiceAccountsFromClusterRoleBindings(t *testing.T) {
	clientset := createTestServiceAccounts(t)

	clusterRoleBinding1 := testutils.CreateTestClusterRoleBinding(testutils.TestNamespace, "test-crb1", "test-sa1")
	_, err := clientset.RbacV1().ClusterRoleBindings().Create(context.TODO(), clusterRoleBinding1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "clusterRoleBinding", err)
	}

	serviceAccountWithCRB, err := getServiceAccountsFromClusterRoleBindings(context.Background(), clientset, testutils.TestNamespace)
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	if len(serviceAccountWithCRB) != 1 {
		t.Errorf("Expected 1 serviceAccount without CRB, got %d", len(serviceAccountWithCRB))
	}

	if serviceAccountWithCRB[0] != "test-sa1" {
		t.Errorf("Expected 'test-sa1', got %s", serviceAccountWithCRB[0])
	}

}

func TestGetServiceAccountsFromRoleBindings(t *testing.T) {
	clientset := createTestServiceAccounts(t)

	testRoleRef := testutils.CreateTestRoleRef("test-role")
	roleBinding1 := testutils.CreateTestRoleBinding(testutils.TestNamespace, "test-crb1", "test-sa1", testRoleRef)
	_, err := clientset.RbacV1().RoleBindings(testutils.TestNamespace).Create(context.TODO(), roleBinding1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "roleBinding", err)
	}

	serviceAccountWithRB, err := getServiceAccountsFromRoleBindings(context.Background(), clientset, testutils.TestNamespace)
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	if len(serviceAccountWithRB) != 1 {
		t.Errorf("Expected 1 serviceAccount without CRB, got %d", len(serviceAccountWithRB))
	}

	if serviceAccountWithRB[0] != "test-sa1" {
		t.Errorf("Expected 'test-sa1', got %s", serviceAccountWithRB[0])
	}
}

func TestRetrieveUsedSA(t *testing.T) {
	var volumeList []corev1.Volume
	clientset := createTestServiceAccounts(t)

	testVolume := testutils.CreateTestVolume("test-volume1", "test-pvc")
	volumeList = append(volumeList, *testVolume)

	podWithSA := testutils.CreateTestPod(testutils.TestNamespace, "test-pod1", "test-sa1", volumeList, testutils.AppLabels)
	_, err := clientset.CoreV1().Pods(testutils.TestNamespace).Create(context.TODO(), podWithSA, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pod", err)
	}
	serviceAccountUsedByPod, _, _, err := retrieveUsedSA(context.Background(), clientset, testutils.TestNamespace)
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	if len(serviceAccountUsedByPod) != 1 {
		t.Errorf("Expected 2 serviceAccount Used by pod, got %d", len(serviceAccountUsedByPod))
	}

	if serviceAccountUsedByPod[0] != "test-sa1" {
		t.Errorf("Expected 'test-sa1', got %s", serviceAccountUsedByPod[0])
	}

}

func TestRetrieveServiceAccountNames(t *testing.T) {
	clientset := createTestServiceAccounts(t)
	serviceAccountNames, _, err := retrieveServiceAccountNames(clientset, testutils.TestNamespace, &filters.Options{})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if len(serviceAccountNames) != 2 {
		t.Errorf("Expected 2 serviceAccounts , got %d", len(serviceAccountNames))
	}
}

func TestProcessNamespaceSA(t *testing.T) {
	clientset := createTestServiceAccounts(t)
	var volumeList []corev1.Volume

	testVolume := testutils.CreateTestVolume("test-volume1", "test-pvc")
	volumeList = append(volumeList, *testVolume)

	testRoleRef := testutils.CreateTestRoleRef("test-role")

	roleBinding1 := testutils.CreateTestRoleBinding(testutils.TestNamespace, "test-crb1", "test-sa1", testRoleRef)
	_, err := clientset.RbacV1().RoleBindings(testutils.TestNamespace).Create(context.TODO(), roleBinding1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "roleBinding", err)
	}

	podWithSA := testutils.CreateTestPod(testutils.TestNamespace, "test-pod1", "test-sa1", volumeList, testutils.AppLabels)
	_, err = clientset.CoreV1().Pods(testutils.TestNamespace).Create(context.TODO(), podWithSA, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pod", err)
	}

	unusedServiceAccounts, err := processNamespaceSA(clientset, testutils.TestNamespace, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if len(unusedServiceAccounts) != 2 {
		t.Errorf("Expected 2 serviceAccount Used by pod, got %d", len(unusedServiceAccounts))
	}

	if unusedServiceAccounts[0].Name != "test-sa2" {
		t.Errorf("Expected 'test-sa2', got %s", unusedServiceAccounts[0])
	}
}

func TestGetUnusedServiceAccountsStructured(t *testing.T) {
	clientset := createTestServiceAccounts(t)

	clusterRoleBinding1 := testutils.CreateTestClusterRoleBinding(testutils.TestNamespace, "test-crb1", "test-sa1")
	_, err := clientset.RbacV1().ClusterRoleBindings().Create(context.TODO(), clusterRoleBinding1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "clusterRoleBinding", err)
	}

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedServiceAccounts(&filters.Options{}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedServiceAccountsStructured: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		testutils.TestNamespace: {
			"ServiceAccount": {
				"test-sa2",
				"test-sa4",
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

func createTestServiceAccountsWithOwnerReferences(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testutils.TestNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testutils.TestNamespace, err)
	}

	// ServiceAccount with ownerReferences (should be ignored when --ignore-owner-references is true)
	saWithOwner := testutils.CreateTestServiceAccount(testutils.TestNamespace, "test-sa-with-owner", testutils.AppLabels)
	saWithOwner.OwnerReferences = []v1.OwnerReference{
		{
			APIVersion: "v1",
			Kind:       "Namespace",
			Name:       "test-namespace",
			UID:        "test-uid",
		},
	}
	_, err = clientset.CoreV1().ServiceAccounts(testutils.TestNamespace).Create(context.TODO(), saWithOwner, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ServiceAccount with ownerReferences: %v", err)
	}

	// ServiceAccount without ownerReferences (should be included)
	saWithoutOwner := testutils.CreateTestServiceAccount(testutils.TestNamespace, "test-sa-without-owner", testutils.AppLabels)
	_, err = clientset.CoreV1().ServiceAccounts(testutils.TestNamespace).Create(context.TODO(), saWithoutOwner, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ServiceAccount without ownerReferences: %v", err)
	}

	return clientset
}

func TestProcessNamespaceSAWithOwnerReferences(t *testing.T) {
	clientset := createTestServiceAccountsWithOwnerReferences(t)

	// Test with --ignore-owner-references=false (default behavior)
	unusedServiceAccounts, err := processNamespaceSA(clientset, testutils.TestNamespace, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	// Should include both ServiceAccounts (with and without ownerReferences)
	if len(unusedServiceAccounts) != 2 {
		t.Errorf("Expected 2 unused ServiceAccounts, got %d", len(unusedServiceAccounts))
	}

	// Test with --ignore-owner-references=true
	unusedServiceAccounts, err = processNamespaceSA(clientset, testutils.TestNamespace, &filters.Options{IgnoreOwnerReferences: true}, common.Opts{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	// Should only include ServiceAccount without ownerReferences
	if len(unusedServiceAccounts) != 1 {
		t.Errorf("Expected 1 unused ServiceAccount when ignoring ownerReferences, got %d", len(unusedServiceAccounts))
	}

	if unusedServiceAccounts[0].Name != "test-sa-without-owner" {
		t.Errorf("Expected 'test-sa-without-owner', got %s", unusedServiceAccounts[0].Name)
	}
}

func init() {
	scheme.Scheme = runtime.NewScheme()
	_ = appsv1.AddToScheme(scheme.Scheme)
}
