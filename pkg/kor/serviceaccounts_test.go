package kor

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/kubernetes/scheme"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

func createTestServiceAccounts(t *testing.T) *fake.Clientset {

	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testNamespace, err)
	}

	sa1 := CreateTestServiceAccount(testNamespace, "test-sa1", AppLabels)
	_, err = clientset.CoreV1().ServiceAccounts(testNamespace).Create(context.TODO(), sa1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ServiceAccount", err)
	}

	sa2 := CreateTestServiceAccount(testNamespace, "test-sa2", AppLabels)
	_, err = clientset.CoreV1().ServiceAccounts(testNamespace).Create(context.TODO(), sa2, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ServiceAccount", err)
	}

	sa3 := CreateTestServiceAccount(testNamespace, "test-sa3", UsedLabels)
	_, err = clientset.CoreV1().ServiceAccounts(testNamespace).Create(context.TODO(), sa3, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ServiceAccount", err)
	}

	sa4 := CreateTestServiceAccount(testNamespace, "test-sa4", UnusedLabels)
	_, err = clientset.CoreV1().ServiceAccounts(testNamespace).Create(context.TODO(), sa4, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ServiceAccount", err)
	}

	return clientset
}

func TestRetrieveBoundServiceAccounts(t *testing.T) {
	roleRef := CreateTestRoleRef("test-role")
	withoutNamespace := CreateTestRoleBinding(testNamespace, "without-namespace", "test-sa1", roleRef)
	withoutNamespace.Subjects[0].Namespace = ""
	otherNamespace := CreateTestRoleBinding(testNamespace, "other-namespace", "test-sa2", roleRef)
	otherNamespace.Subjects[0].Namespace = "other"
	user := CreateTestRoleBinding(testNamespace, "user", "test-user", roleRef)
	user.Subjects[0].Kind = "User"

	clientset := fake.NewClientset(
		withoutNamespace,
		otherNamespace,
		user,
		CreateTestClusterRoleBinding(testNamespace, "test-crb", "test-sa3"),
	)

	got, err := retrieveBoundServiceAccounts(context.Background(), clientset)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	expected := map[string][]string{
		testNamespace: {"test-sa1", "test-sa3"},
		"other":       {"test-sa2"},
	}
	if !reflect.DeepEqual(got, expected) {
		t.Errorf("Expected %v, got %v", expected, got)
	}
}

// TestServiceAccountsBoundAcrossNamespaces checks that a ServiceAccount counts as used if a
// RoleBinding of another namespace refers to it, and that a binding for a ServiceAccount of
// another namespace doesn't count for one with the same name.
func TestServiceAccountsBoundAcrossNamespaces(t *testing.T) {
	clientset := createTestServiceAccounts(t)
	roleRef := CreateTestRoleRef("test-role")

	fromOtherNamespace := CreateTestRoleBinding("other", "test-rb1", "test-sa1", roleRef)
	fromOtherNamespace.Subjects[0].Namespace = testNamespace
	forOtherNamespace := CreateTestRoleBinding(testNamespace, "test-rb2", "test-sa2", roleRef)
	forOtherNamespace.Subjects[0].Namespace = "other"
	for _, rb := range []*rbacv1.RoleBinding{fromOtherNamespace, forOtherNamespace} {
		if _, err := clientset.RbacV1().RoleBindings(rb.Namespace).Create(context.TODO(), rb, v1.CreateOptions{}); err != nil {
			t.Fatalf("Error creating fake %s: %v", "RoleBinding", err)
		}
	}
	crb := CreateTestClusterRoleBinding("other", "test-crb", "test-sa2")
	if _, err := clientset.RbacV1().ClusterRoleBindings().Create(context.TODO(), crb, v1.CreateOptions{}); err != nil {
		t.Fatalf("Error creating fake %s: %v", "ClusterRoleBinding", err)
	}

	output, err := GetUnusedServiceAccounts(&filters.Options{IncludeNamespaces: []string{testNamespace}}, clientset, "json", common.Opts{GroupBy: "namespace"})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	var got map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &got); err != nil {
		t.Fatalf("Error unmarshaling output: %v", err)
	}
	// test-sa4 is labelled as unused
	expected := []string{"test-sa2", "test-sa4"}
	if !reflect.DeepEqual(got[testNamespace]["ServiceAccount"], expected) {
		t.Errorf("Expected unused ServiceAccounts %v, got %v", expected, got)
	}
}

func TestRetrieveUsedServiceAccounts(t *testing.T) {
	var volumeList []corev1.Volume
	clientset := createTestServiceAccounts(t)

	testVolume := CreateTestVolume("test-volume1", "test-pvc")
	volumeList = append(volumeList, *testVolume)

	podWithServiceAccount := CreateTestPod(testNamespace, "test-pod1", "test-sa1", volumeList, AppLabels)
	_, err := clientset.CoreV1().Pods(testNamespace).Create(context.TODO(), podWithServiceAccount, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pod", err)
	}
	serviceAccountUsedByPod, err := retrieveUsedServiceAccounts(context.Background(), clientset, testNamespace)
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	if len(serviceAccountUsedByPod) != 1 {
		t.Errorf("Expected 2 ServiceAccount Used by Pod, got %d", len(serviceAccountUsedByPod))
	}

	if serviceAccountUsedByPod[0] != "test-sa1" {
		t.Errorf("Expected 'test-sa1', got %s", serviceAccountUsedByPod[0])
	}

}

func TestRetrieveServiceAccountNames(t *testing.T) {
	clientset := createTestServiceAccounts(t)
	serviceAccountNames, _, err := retrieveServiceAccountNames(clientset, testNamespace, &filters.Options{})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if len(serviceAccountNames) != 2 {
		t.Errorf("Expected 2 ServiceAccounts , got %d", len(serviceAccountNames))
	}
}

func TestProcessNamespaceServiceAccounts(t *testing.T) {
	clientset := createTestServiceAccounts(t)
	var volumeList []corev1.Volume

	testVolume := CreateTestVolume("test-volume1", "test-pvc")
	volumeList = append(volumeList, *testVolume)

	testRoleRef := CreateTestRoleRef("test-role")

	roleBinding1 := CreateTestRoleBinding(testNamespace, "test-crb1", "test-sa1", testRoleRef)
	_, err := clientset.RbacV1().RoleBindings(testNamespace).Create(context.TODO(), roleBinding1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "RoleBinding", err)
	}

	podWithServiceAccount := CreateTestPod(testNamespace, "test-pod1", "test-sa1", volumeList, AppLabels)
	_, err = clientset.CoreV1().Pods(testNamespace).Create(context.TODO(), podWithServiceAccount, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pod", err)
	}

	unusedServiceAccounts, err := processNamespaceServiceAccounts(clientset, testNamespace, []string{"test-sa1"}, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if len(unusedServiceAccounts) != 2 {
		t.Errorf("Expected 2 ServiceAccount Used by Pod, got %d", len(unusedServiceAccounts))
	}

	if unusedServiceAccounts[0].Name != "test-sa2" {
		t.Errorf("Expected 'test-sa2', got %s", unusedServiceAccounts[0])
	}
}

func TestGetUnusedServiceAccountsStructured(t *testing.T) {
	clientset := createTestServiceAccounts(t)

	clusterRoleBinding1 := CreateTestClusterRoleBinding(testNamespace, "test-crb1", "test-sa1")
	_, err := clientset.RbacV1().ClusterRoleBindings().Create(context.TODO(), clusterRoleBinding1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ClusterRoleBinding", err)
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
		testNamespace: {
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
		ObjectMeta: v1.ObjectMeta{Name: testNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testNamespace, err)
	}

	// ServiceAccount with ownerReferences (should be ignored when --ignore-owner-references is true)
	saWithOwner := CreateTestServiceAccount(testNamespace, "test-sa-with-owner", AppLabels)
	saWithOwner.OwnerReferences = []v1.OwnerReference{
		{
			APIVersion: "v1",
			Kind:       "Namespace",
			Name:       "test-namespace",
			UID:        "test-uid",
		},
	}
	_, err = clientset.CoreV1().ServiceAccounts(testNamespace).Create(context.TODO(), saWithOwner, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ServiceAccount with ownerReferences: %v", err)
	}

	// ServiceAccount without ownerReferences (should be included)
	saWithoutOwner := CreateTestServiceAccount(testNamespace, "test-sa-without-owner", AppLabels)
	_, err = clientset.CoreV1().ServiceAccounts(testNamespace).Create(context.TODO(), saWithoutOwner, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ServiceAccount without ownerReferences: %v", err)
	}

	return clientset
}

func TestProcessNamespaceServiceAccountsWithOwnerReferences(t *testing.T) {
	clientset := createTestServiceAccountsWithOwnerReferences(t)

	// Test with --ignore-owner-references=false (default behavior)
	unusedServiceAccounts, err := processNamespaceServiceAccounts(clientset, testNamespace, nil, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	// Should include both ServiceAccounts (with and without ownerReferences)
	if len(unusedServiceAccounts) != 2 {
		t.Errorf("Expected 2 unused ServiceAccounts, got %d", len(unusedServiceAccounts))
	}

	// Test with --ignore-owner-references=true
	unusedServiceAccounts, err = processNamespaceServiceAccounts(clientset, testNamespace, nil, &filters.Options{IgnoreOwnerReferences: true}, common.Opts{})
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
