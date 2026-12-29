package resources

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/kubernetes/scheme"
	clienttesting "k8s.io/client-go/testing"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/testutils"
)

func createTestClusterRoleBindings(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testutils.TestNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testutils.TestNamespace, err)
	}

	// Create another namespace for testing cross-namespace service accounts
	_, err = clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: "other-namespace"},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", "other-namespace", err)
	}

	// Create test ClusterRoleBinding with non-existing ClusterRole
	crb1 := testutils.CreateTestClusterRoleBindingRoleRef(
		testutils.TestNamespace,
		"test-crb1",
		"sa1",
		&rbacv1.RoleRef{
			Kind: "ClusterRole",
			Name: "non-existing-cluster-role",
		})
	_, err = clientset.RbacV1().ClusterRoleBindings().Create(context.TODO(), crb1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ClusterRoleBinding: crb1", err)
	}

	// Create test ClusterRoleBinding with non-existing ServiceAccount
	testClusterRole := testutils.CreateTestClusterRole("existing-cluster-role", testutils.AppLabels)
	_, err = clientset.RbacV1().ClusterRoles().Create(context.TODO(), testClusterRole, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ClusterRole", err)
	}

	crb2 := testutils.CreateTestClusterRoleBindingRoleRef(
		testutils.TestNamespace,
		"test-crb2",
		"non-existing-service-account",
		&rbacv1.RoleRef{
			Kind: "ClusterRole",
			Name: "existing-cluster-role",
		})
	_, err = clientset.RbacV1().ClusterRoleBindings().Create(context.TODO(), crb2, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ClusterRoleBinding: crb2", err)
	}

	// Create test ClusterRoleBinding that should NOT be unused (has valid SA and CR)
	sa3 := testutils.CreateTestServiceAccount(testutils.TestNamespace, "existing-service-account", testutils.AppLabels)
	_, err = clientset.CoreV1().ServiceAccounts(testutils.TestNamespace).Create(context.TODO(), sa3, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ServiceAccount", err)
	}

	crb3 := testutils.CreateTestClusterRoleBindingRoleRef(
		testutils.TestNamespace,
		"test-crb3",
		"existing-service-account",
		&rbacv1.RoleRef{
			Kind: "ClusterRole",
			Name: "existing-cluster-role",
		})
	_, err = clientset.RbacV1().ClusterRoleBindings().Create(context.TODO(), crb3, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ClusterRoleBinding: crb3", err)
	}

	// Create test ClusterRoleBinding with mixed subjects (one exists, one doesn't)
	crb4 := testutils.CreateTestClusterRoleBindingRoleRef(
		testutils.TestNamespace,
		"test-crb4",
		"non-existing-service-account",
		&rbacv1.RoleRef{
			Kind: "ClusterRole",
			Name: "existing-cluster-role",
		})

	// Add existing SA to the subjects
	existingSubject := testutils.CreateTestRbacSubject(testutils.TestNamespace, "existing-service-account")
	crb4.Subjects = append(crb4.Subjects, *existingSubject)
	_, err = clientset.RbacV1().ClusterRoleBindings().Create(context.TODO(), crb4, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ClusterRoleBinding: crb4", err)
	}

	// Create ClusterRoleBinding with ServiceAccount from different namespace
	sa5 := testutils.CreateTestServiceAccount("other-namespace", "cross-ns-service-account", testutils.AppLabels)
	_, err = clientset.CoreV1().ServiceAccounts("other-namespace").Create(context.TODO(), sa5, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ServiceAccount in other-namespace", err)
	}

	crb5 := testutils.CreateTestClusterRoleBindingRoleRef(
		"other-namespace",
		"test-crb5",
		"cross-ns-service-account",
		&rbacv1.RoleRef{
			Kind: "ClusterRole",
			Name: "existing-cluster-role",
		})
	_, err = clientset.RbacV1().ClusterRoleBindings().Create(context.TODO(), crb5, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ClusterRoleBinding: crb5", err)
	}

	// Create ClusterRoleBinding with kor/used=true (should be filtered out even if unused)
	crb6 := testutils.CreateTestClusterRoleBindingRoleRef(
		testutils.TestNamespace,
		"test-crb6",
		"non-existing-service-account-used-true",
		&rbacv1.RoleRef{
			Kind: "ClusterRole",
			Name: "existing-cluster-role",
		})
	crb6.Labels = map[string]string{"kor/used": "true"}
	_, err = clientset.RbacV1().ClusterRoleBindings().Create(context.TODO(), crb6, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ClusterRoleBinding: crb6", err)
	}

	// Create ClusterRoleBinding with kor/used=false (should be included in unused results)
	crb7 := testutils.CreateTestClusterRoleBindingRoleRef(
		testutils.TestNamespace,
		"test-crb7",
		"non-existing-service-account-used-false",
		&rbacv1.RoleRef{
			Kind: "ClusterRole",
			Name: "existing-cluster-role",
		})
	crb7.Labels = map[string]string{"kor/used": "false"}
	_, err = clientset.RbacV1().ClusterRoleBindings().Create(context.TODO(), crb7, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ClusterRoleBinding: crb7", err)
	}

	return clientset
}

func TestProcessClusterRoleBindings(t *testing.T) {
	clientset := createTestClusterRoleBindings(t)

	unusedClusterRoleBindings, err := processClusterRoleBindings(clientset, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	// We expect crb1 (bad ClusterRole), crb2 (bad SA), and crb7 (kor/used=false) to be unused
	// crb3 should be used (valid SA and CR)
	// crb4 should be used (has at least one valid SA)
	// crb5 should be used (valid cross-namespace SA and CR)
	// crb6 should be filtered out (kor/used=true even though it has non-existing SA)
	expectedClusterRoleBindingNames := []string{"test-crb1", "test-crb2", "test-crb7"}

	if len(unusedClusterRoleBindings) != len(expectedClusterRoleBindingNames) {
		t.Errorf("Expected %d unused cluster role bindings, got %d", len(expectedClusterRoleBindingNames), len(unusedClusterRoleBindings))
	}

	foundNames := make(map[string]bool)
	for _, crb := range unusedClusterRoleBindings {
		foundNames[crb.Name] = true
	}

	for _, expectedName := range expectedClusterRoleBindingNames {
		if !foundNames[expectedName] {
			t.Errorf("Expected to find unused ClusterRoleBinding %s, but it was not in the results", expectedName)
		}
	}

	// Verify reasons
	for _, crb := range unusedClusterRoleBindings {
		if crb.Name == "test-crb1" && crb.Reason != "ClusterRoleBinding references a non-existing ClusterRole" {
			t.Errorf("Expected reason for crb1 to be about non-existing ClusterRole, got: %s", crb.Reason)
		}
		if crb.Name == "test-crb2" && crb.Reason != "ClusterRoleBinding references a non-existing ServiceAccount" {
			t.Errorf("Expected reason for crb2 to be about non-existing ServiceAccount, got: %s", crb.Reason)
		}
		if crb.Name == "test-crb7" && crb.Reason != "Marked with unused label" {
			t.Errorf("Expected reason for crb7 to be about unused label, got: %s", crb.Reason)
		}
	}
}

func TestProcessClusterRoleBindingsWithMixedSubjects(t *testing.T) {
	clientset := fake.NewClientset()

	// Create a namespace
	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testutils.TestNamespace},
	}, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testutils.TestNamespace, err)
	}

	// Create a valid ClusterRole
	testClusterRole := testutils.CreateTestClusterRole("valid-cluster-role", testutils.AppLabels)
	_, err = clientset.RbacV1().ClusterRoles().Create(context.TODO(), testClusterRole, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating ClusterRole: %v", err)
	}

	// Create a valid ServiceAccount
	sa := testutils.CreateTestServiceAccount(testutils.TestNamespace, "valid-sa", testutils.AppLabels)
	_, err = clientset.CoreV1().ServiceAccounts(testutils.TestNamespace).Create(context.TODO(), sa, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating ServiceAccount: %v", err)
	}

	// Create ClusterRoleBinding with mixed subjects (User + ServiceAccount)
	crb := testutils.CreateTestClusterRoleBindingRoleRef(
		testutils.TestNamespace,
		"mixed-subjects-crb",
		"valid-sa",
		&rbacv1.RoleRef{
			Kind: "ClusterRole",
			Name: "valid-cluster-role",
		})

	// Add a User subject
	userSubject := rbacv1.Subject{
		Kind:     "User",
		Name:     "alice",
		APIGroup: "rbac.authorization.k8s.io",
	}
	crb.Subjects = append(crb.Subjects, userSubject)

	_, err = clientset.RbacV1().ClusterRoleBindings().Create(context.TODO(), crb, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating ClusterRoleBinding: %v", err)
	}

	unusedClusterRoleBindings, err := processClusterRoleBindings(clientset, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	// Should be 0 unused since we have mixed subjects (User + ServiceAccount) and we assume Users exist
	if len(unusedClusterRoleBindings) != 0 {
		t.Errorf("Expected 0 unused cluster role bindings with mixed subjects, got %d", len(unusedClusterRoleBindings))
	}
}

func TestGetUnusedClusterRoleBindingStructured(t *testing.T) {
	clientset := createTestClusterRoleBindings(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedClusterRoleBindings(&filters.Options{}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedClusterRoleBindingStructured: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		"": {
			"ClusterRoleBinding": {
				"test-crb1",
				"test-crb2",
				"test-crb7",
			},
		},
	}

	var actualOutput map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actualOutput); err != nil {
		t.Fatalf("Error unmarshaling actual output: %v", err)
	}

	if !reflect.DeepEqual(expectedOutput, actualOutput) {
		t.Errorf("Expected output does not match actual output")
		t.Errorf("Expected: %+v", expectedOutput)
		t.Errorf("Actual: %+v", actualOutput)
	}
}

func TestIsUsingValidServiceAccountClusterScoped(t *testing.T) {
	// Create clientset with test ServiceAccounts
	clientset := fake.NewClientset()

	// Create namespaces
	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: "namespace1"},
	}, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating namespace1: %v", err)
	}

	_, err = clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: "namespace2"},
	}, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating namespace2: %v", err)
	}

	// Create ServiceAccounts
	_, err = clientset.CoreV1().ServiceAccounts("namespace1").Create(context.TODO(), &corev1.ServiceAccount{
		ObjectMeta: v1.ObjectMeta{Name: "sa1"},
	}, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating sa1: %v", err)
	}

	_, err = clientset.CoreV1().ServiceAccounts("namespace1").Create(context.TODO(), &corev1.ServiceAccount{
		ObjectMeta: v1.ObjectMeta{Name: "sa2"},
	}, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating sa2: %v", err)
	}

	_, err = clientset.CoreV1().ServiceAccounts("namespace2").Create(context.TODO(), &corev1.ServiceAccount{
		ObjectMeta: v1.ObjectMeta{Name: "sa3"},
	}, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating sa3: %v", err)
	}

	// Test case 1: valid SA exists
	subjects := []rbacv1.Subject{
		{
			Kind:      "ServiceAccount",
			Name:      "sa1",
			Namespace: "namespace1",
		},
	}

	if !isUsingValidServiceAccountClusterScoped(context.Background(), subjects, clientset) {
		t.Errorf("Expected to find valid ServiceAccount sa1 in namespace1")
	}

	// Test case 2: SA doesn't exist
	subjects = []rbacv1.Subject{
		{
			Kind:      "ServiceAccount",
			Name:      "non-existing-sa",
			Namespace: "namespace1",
		},
	}

	if isUsingValidServiceAccountClusterScoped(context.Background(), subjects, clientset) {
		t.Errorf("Expected NOT to find ServiceAccount non-existing-sa")
	}

	// Test case 3: namespace doesn't exist
	subjects = []rbacv1.Subject{
		{
			Kind:      "ServiceAccount",
			Name:      "sa1",
			Namespace: "non-existing-namespace",
		},
	}

	if isUsingValidServiceAccountClusterScoped(context.Background(), subjects, clientset) {
		t.Errorf("Expected NOT to find ServiceAccount sa1 in non-existing-namespace")
	}

	// Test case 4: multiple subjects, at least one valid
	subjects = []rbacv1.Subject{
		{
			Kind:      "ServiceAccount",
			Name:      "non-existing-sa",
			Namespace: "namespace1",
		},
		{
			Kind:      "ServiceAccount",
			Name:      "sa3",
			Namespace: "namespace2",
		},
	}

	if !isUsingValidServiceAccountClusterScoped(context.Background(), subjects, clientset) {
		t.Errorf("Expected to find at least one valid ServiceAccount")
	}

	// Test case 5: mixed subjects with Users (Users should be ignored)
	subjects = []rbacv1.Subject{
		{
			Kind:     "User",
			Name:     "alice",
			APIGroup: "rbac.authorization.k8s.io",
		},
		{
			Kind:      "ServiceAccount",
			Name:      "sa1",
			Namespace: "namespace1",
		},
	}

	if !isUsingValidServiceAccountClusterScoped(context.Background(), subjects, clientset) {
		t.Errorf("Expected to find valid ServiceAccount even when Users are present")
	}

	// Test case 6: only Users (should return true since we assume Users exist)
	subjects = []rbacv1.Subject{
		{
			Kind:     "User",
			Name:     "alice",
			APIGroup: "rbac.authorization.k8s.io",
		},
		{
			Kind:     "User",
			Name:     "bob",
			APIGroup: "rbac.authorization.k8s.io",
		},
	}

	if !isUsingValidServiceAccountClusterScoped(context.Background(), subjects, clientset) {
		t.Errorf("Expected to find valid subjects when only Users are present (we assume they exist)")
	}
}

// Filters, exceptions and kor/used labels decide which ClusterRoleBindings are reported, not whether the
// ClusterRole a ClusterRoleBinding references exists.
func TestProcessClusterRoleBindingsClusterRoleExistenceIgnoresFilters(t *testing.T) {
	config, err := core.UnmarshalConfig(clusterRolesConfig)
	if err != nil {
		t.Fatalf("Error reading ClusterRole exceptions: %v", err)
	}
	if excepted, err := core.IsResourceException("view", "", config.ExceptionClusterRoles); err != nil || !excepted {
		t.Fatalf("Expected ClusterRole view to be a built-in exception, got %v (error: %v)", excepted, err)
	}

	clientset := fake.NewClientset()

	_, err = clientset.CoreV1().ServiceAccounts(testutils.TestNamespace).Create(context.TODO(), testutils.CreateTestServiceAccount(testutils.TestNamespace, "existing-sa", nil), v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ServiceAccount: %v", err)
	}

	clusterRoles := map[string]map[string]string{
		// "view" is a built-in exception of the ClusterRole check.
		"view":                  nil,
		"existing-cluster-role": nil,
		"platform-cluster-role": {"team": "platform"},
		"marked-cluster-role":   {"kor/used": "false"},
		"owned-cluster-role":    nil,
	}
	for name, labels := range clusterRoles {
		clusterRole := testutils.CreateTestClusterRole(name, labels)
		if name == "owned-cluster-role" {
			clusterRole.OwnerReferences = []v1.OwnerReference{{APIVersion: "v1", Kind: "Namespace", Name: "owner", UID: "owner-uid"}}
		}
		_, err = clientset.RbacV1().ClusterRoles().Create(context.TODO(), clusterRole, v1.CreateOptions{})
		if err != nil {
			t.Fatalf("Error creating fake ClusterRole %s: %v", name, err)
		}
	}

	clusterRoleBindings := map[string]string{
		"to-existing-cluster-role": "existing-cluster-role",
		"to-excepted-cluster-role": "view",
		"to-filtered-cluster-role": "platform-cluster-role",
		"to-marked-cluster-role":   "marked-cluster-role",
		"to-owned-cluster-role":    "owned-cluster-role",
		"to-missing-cluster-role":  "missing-cluster-role",
	}
	for name, clusterRole := range clusterRoleBindings {
		clusterRoleBinding := testutils.CreateTestClusterRoleBindingRoleRef(testutils.TestNamespace, name, "existing-sa", testutils.CreateTestRoleRefForClusterRole(clusterRole))
		_, err = clientset.RbacV1().ClusterRoleBindings().Create(context.TODO(), clusterRoleBinding, v1.CreateOptions{})
		if err != nil {
			t.Fatalf("Error creating fake ClusterRoleBinding %s: %v", name, err)
		}
	}

	expected := map[string]string{
		"to-missing-cluster-role": "ClusterRoleBinding references a non-existing ClusterRole",
	}

	tests := []struct {
		name       string
		filterOpts *filters.Options
	}{
		{"no filters", &filters.Options{}},
		{"exclude labels", &filters.Options{ExcludeLabels: []string{"team=platform"}}},
		{"ignore owner references", &filters.Options{IgnoreOwnerReferences: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			unusedClusterRoleBindings, err := processClusterRoleBindings(clientset, tt.filterOpts, common.Opts{})
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}

			got := make(map[string]string, len(unusedClusterRoleBindings))
			for _, crb := range unusedClusterRoleBindings {
				got[crb.Name] = crb.Reason
			}
			if !reflect.DeepEqual(got, expected) {
				t.Errorf("Expected unused cluster role bindings %v, got %v", expected, got)
			}
		})
	}
}

func TestProcessClusterRoleBindingsServiceAccountLookupError(t *testing.T) {
	const otherNamespace = "other-namespace"

	clientset := fake.NewClientset()

	_, err := clientset.RbacV1().ClusterRoles().Create(context.TODO(), testutils.CreateTestClusterRole("existing-cluster-role", nil), v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ClusterRole: %v", err)
	}

	// Reading service accounts of the other namespace is not allowed, so we cannot tell if "builder" exists.
	clientset.PrependReactor("get", "serviceaccounts", func(action clienttesting.Action) (bool, runtime.Object, error) {
		if action.GetNamespace() != otherNamespace {
			return false, nil, nil
		}
		return true, nil, apierrors.NewForbidden(corev1.Resource("serviceaccounts"), "builder", errors.New("not allowed"))
	})

	clusterRoleBindings := map[string]string{
		"lookup-forbidden": otherNamespace,
		"lookup-not-found": testutils.TestNamespace,
	}
	for name, namespace := range clusterRoleBindings {
		clusterRoleBinding := testutils.CreateTestClusterRoleBindingRoleRef(namespace, name, "builder", testutils.CreateTestRoleRefForClusterRole("existing-cluster-role"))
		_, err = clientset.RbacV1().ClusterRoleBindings().Create(context.TODO(), clusterRoleBinding, v1.CreateOptions{})
		if err != nil {
			t.Fatalf("Error creating fake ClusterRoleBinding %s: %v", name, err)
		}
	}

	unusedClusterRoleBindings, err := processClusterRoleBindings(clientset, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	var got []string
	for _, crb := range unusedClusterRoleBindings {
		got = append(got, crb.Name)
	}
	expected := []string{"lookup-not-found"}
	if !testutils.StringSlicesEqual(got, expected) {
		t.Errorf("Expected unused cluster role bindings %v, got %v", expected, got)
	}
}

func TestProcessClusterRoleBindingsWithoutSubjects(t *testing.T) {
	clientset := fake.NewClientset()

	_, err := clientset.RbacV1().ClusterRoles().Create(context.TODO(), testutils.CreateTestClusterRole("existing-cluster-role", nil), v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ClusterRole: %v", err)
	}

	clusterRoleBindings := map[string]string{
		"no-subjects":              "existing-cluster-role",
		"no-subjects-missing-role": "missing-cluster-role",
	}
	for name, clusterRole := range clusterRoleBindings {
		clusterRoleBinding := testutils.CreateTestClusterRoleBindingRoleRef(testutils.TestNamespace, name, "unused", testutils.CreateTestRoleRefForClusterRole(clusterRole))
		clusterRoleBinding.Subjects = nil
		_, err = clientset.RbacV1().ClusterRoleBindings().Create(context.TODO(), clusterRoleBinding, v1.CreateOptions{})
		if err != nil {
			t.Fatalf("Error creating fake ClusterRoleBinding %s: %v", name, err)
		}
	}

	unusedClusterRoleBindings, err := processClusterRoleBindings(clientset, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	got := make(map[string]string, len(unusedClusterRoleBindings))
	for _, crb := range unusedClusterRoleBindings {
		got[crb.Name] = crb.Reason
	}
	// A missing ClusterRole is reported first, as it is the more specific problem.
	expected := map[string]string{
		"no-subjects":              "ClusterRoleBinding has no subjects",
		"no-subjects-missing-role": "ClusterRoleBinding references a non-existing ClusterRole",
	}
	if !reflect.DeepEqual(got, expected) {
		t.Errorf("Expected unused cluster role bindings %v, got %v", expected, got)
	}
}

func init() {
	scheme.Scheme = runtime.NewScheme()
	_ = appsv1.AddToScheme(scheme.Scheme)
}
