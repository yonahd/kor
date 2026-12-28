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
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/kubernetes/scheme"
	clienttesting "k8s.io/client-go/testing"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/testutils"
)

func createTestRoleBindings(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testutils.TestNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testutils.TestNamespace, err)
	}

	rb1 := testutils.CreateTestRoleBinding(
		testutils.TestNamespace,
		"test-rb1",
		"sa1",
		&rbacv1.RoleRef{
			Kind: "Role",
			Name: "non-exists-role",
		})
	_, err = clientset.RbacV1().RoleBindings(testutils.TestNamespace).Create(context.TODO(), rb1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "RoleBinding: rb1", err)
	}

	rb2 := testutils.CreateTestRoleBinding(
		testutils.TestNamespace,
		"test-rb2",
		"sa2",
		&rbacv1.RoleRef{
			Kind: "ClusterRole",
			Name: "non-existing-cluster-rule",
		})
	_, err = clientset.RbacV1().RoleBindings(testutils.TestNamespace).Create(context.TODO(), rb2, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "RoleBinding: rb2", err)
	}

	testRole := testutils.CreateTestRole(testutils.TestNamespace, "existing-role", testutils.AppLabels)
	_, err = clientset.RbacV1().Roles(testutils.TestNamespace).Create(context.TODO(), testRole, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Role", err)
	}

	rb3 := testutils.CreateTestRoleBinding(
		testutils.TestNamespace,
		"test-rb3",
		"non-existing-service-account",
		&rbacv1.RoleRef{
			Kind: "Role",
			Name: "existing-role",
		})
	_, err = clientset.RbacV1().RoleBindings(testutils.TestNamespace).Create(context.TODO(), rb3, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "RoleBinding: rb3", err)
	}

	rb4 := testutils.CreateTestRoleBinding(
		testutils.TestNamespace,
		"test-rb4",
		"non-existing-service-account",
		&rbacv1.RoleRef{
			Kind: "Role",
			Name: "existing-role",
		})

	sa4 := testutils.CreateTestServiceAccount(testutils.TestNamespace, "existing-service-account", testutils.AppLabels)
	_, err = clientset.CoreV1().ServiceAccounts(testutils.TestNamespace).Create(context.TODO(), sa4, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ServiceAccount", err)
	}

	rbacSubject := testutils.CreateTestRbacSubject(testutils.TestNamespace, "existing-service-account")
	rb4.Subjects = append(rb4.Subjects, *rbacSubject)
	_, err = clientset.RbacV1().RoleBindings(testutils.TestNamespace).Create(context.TODO(), rb4, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "RoleBinding: rb4", err)
	}
	return clientset
}

func TestProcessNamespaceRoleBindings(t *testing.T) {
	clientset := createTestRoleBindings(t)

	unusedRoleBindings, err := processNamespaceRoleBindings(clientset, testutils.TestNamespace, testClusterRoleNames(t, clientset), &filters.Options{}, common.Opts{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	expectedRoleBindingNames := []string{"test-rb1", "test-rb2", "test-rb3"}

	if len(unusedRoleBindings) != len(expectedRoleBindingNames) {
		t.Errorf("Expected %d unused role bindings, got %d", len(expectedRoleBindingNames), len(unusedRoleBindings))
	}

	for i, rb := range unusedRoleBindings {
		if rb.Name != expectedRoleBindingNames[i] {
			t.Errorf("Expected %s, got %s", expectedRoleBindingNames[i], rb.Name)
		}
	}

}

func TestGetUnusedRoleBindingStructured(t *testing.T) {
	clientset := createTestRoleBindings(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedRoleBindings(&filters.Options{}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedRoleBindingStructured: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		testutils.TestNamespace: {
			"RoleBinding": {
				"test-rb1",
				"test-rb2",
				"test-rb3",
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

func TestProcessNamespaceRoleBindingsServiceAccountNamespace(t *testing.T) {
	const otherNamespace = "other-namespace"

	clientset := fake.NewClientset()

	for _, ns := range []string{testutils.TestNamespace, otherNamespace} {
		_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
			ObjectMeta: v1.ObjectMeta{Name: ns},
		}, v1.CreateOptions{})
		if err != nil {
			t.Fatalf("Error creating namespace %s: %v", ns, err)
		}
	}

	_, err := clientset.RbacV1().Roles(testutils.TestNamespace).Create(context.TODO(), testutils.CreateTestRole(testutils.TestNamespace, "existing-role", testutils.AppLabels), v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake Role: %v", err)
	}

	// "builder" only exists in otherNamespace, "local" only exists in testutils.TestNamespace.
	serviceAccounts := map[string]string{
		"builder": otherNamespace,
		"local":   testutils.TestNamespace,
	}
	for name, ns := range serviceAccounts {
		_, err = clientset.CoreV1().ServiceAccounts(ns).Create(context.TODO(), testutils.CreateTestServiceAccount(ns, name, testutils.AppLabels), v1.CreateOptions{})
		if err != nil {
			t.Fatalf("Error creating fake ServiceAccount %s/%s: %v", ns, name, err)
		}
	}

	roleBindings := []struct {
		name    string
		subject rbacv1.Subject
	}{
		// The ServiceAccount lives in another namespace: the RoleBinding is in use.
		{"cross-namespace-existing", rbacv1.Subject{Kind: "ServiceAccount", Name: "builder", Namespace: otherNamespace}},
		// A ServiceAccount with this name exists in the RoleBinding namespace, but the subject points elsewhere.
		{"cross-namespace-missing", rbacv1.Subject{Kind: "ServiceAccount", Name: "local", Namespace: otherNamespace}},
		// The subject namespace is explicit and matches the RoleBinding namespace.
		{"same-namespace-existing", rbacv1.Subject{Kind: "ServiceAccount", Name: "local", Namespace: testutils.TestNamespace}},
		// An empty subject namespace defaults to the RoleBinding namespace.
		{"implicit-namespace-existing", rbacv1.Subject{Kind: "ServiceAccount", Name: "local"}},
		{"implicit-namespace-missing", rbacv1.Subject{Kind: "ServiceAccount", Name: "builder"}},
	}
	for _, rb := range roleBindings {
		roleBinding := testutils.CreateTestRoleBinding(testutils.TestNamespace, rb.name, "unused", testutils.CreateTestRoleRef("existing-role"))
		roleBinding.Subjects = []rbacv1.Subject{rb.subject}
		_, err = clientset.RbacV1().RoleBindings(testutils.TestNamespace).Create(context.TODO(), roleBinding, v1.CreateOptions{})
		if err != nil {
			t.Fatalf("Error creating fake RoleBinding %s: %v", rb.name, err)
		}
	}

	unusedRoleBindings, err := processNamespaceRoleBindings(clientset, testutils.TestNamespace, testClusterRoleNames(t, clientset), &filters.Options{}, common.Opts{})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	var got []string
	for _, rb := range unusedRoleBindings {
		got = append(got, rb.Name)
	}

	expected := []string{"cross-namespace-missing", "implicit-namespace-missing"}
	if !testutils.StringSlicesEqual(got, expected) {
		t.Errorf("Expected unused role bindings %v, got %v", expected, got)
	}
}

func TestProcessNamespaceRoleBindingsServiceAccountLookupError(t *testing.T) {
	const otherNamespace = "other-namespace"

	clientset := fake.NewClientset()

	_, err := clientset.RbacV1().Roles(testutils.TestNamespace).Create(context.TODO(), testutils.CreateTestRole(testutils.TestNamespace, "existing-role", testutils.AppLabels), v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake Role: %v", err)
	}

	// Reading service accounts of the other namespace is not allowed, so we cannot tell if "builder" exists.
	clientset.PrependReactor("get", "serviceaccounts", func(action clienttesting.Action) (bool, runtime.Object, error) {
		if action.GetNamespace() != otherNamespace {
			return false, nil, nil
		}
		return true, nil, apierrors.NewForbidden(corev1.Resource("serviceaccounts"), "builder", errors.New("not allowed"))
	})

	roleBinding := testutils.CreateTestRoleBinding(testutils.TestNamespace, "cross-namespace", "unused", testutils.CreateTestRoleRef("existing-role"))
	roleBinding.Subjects = []rbacv1.Subject{{Kind: "ServiceAccount", Name: "builder", Namespace: otherNamespace}}
	_, err = clientset.RbacV1().RoleBindings(testutils.TestNamespace).Create(context.TODO(), roleBinding, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake RoleBinding: %v", err)
	}

	unusedRoleBindings, err := processNamespaceRoleBindings(clientset, testutils.TestNamespace, testClusterRoleNames(t, clientset), &filters.Options{}, common.Opts{})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if len(unusedRoleBindings) != 0 {
		t.Errorf("Expected no unused role bindings when the service account lookup fails, got %v", unusedRoleBindings)
	}
}

// Filters, exceptions and kor/used labels decide which RoleBindings are reported, not whether the Role,
// ClusterRole or ServiceAccount a RoleBinding references exists.
func TestProcessNamespaceRoleBindingsReferenceExistenceIgnoresFilters(t *testing.T) {
	config, err := core.UnmarshalConfig(clusterRolesConfig)
	if err != nil {
		t.Fatalf("Error reading ClusterRole exceptions: %v", err)
	}
	if excepted, err := core.IsResourceException("edit", "", config.ExceptionClusterRoles); err != nil || !excepted {
		t.Fatalf("Expected ClusterRole edit to be a built-in exception, got %v (error: %v)", excepted, err)
	}

	clientset := fake.NewClientset()

	// "edit" is a built-in exception of the ClusterRole check.
	_, err = clientset.RbacV1().ClusterRoles().Create(context.TODO(), testutils.CreateTestClusterRole("edit", nil), v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ClusterRole: %v", err)
	}

	roles := map[string]map[string]string{
		"existing-role": nil,
		"platform-role": {"team": "platform"},
		"marked-role":   {"kor/used": "false"},
		"owned-role":    nil,
	}
	for name, labels := range roles {
		role := testutils.CreateTestRole(testutils.TestNamespace, name, labels)
		if name == "owned-role" {
			role.OwnerReferences = []v1.OwnerReference{{APIVersion: "v1", Kind: "Pod", Name: "owner", UID: "owner-uid"}}
		}
		_, err = clientset.RbacV1().Roles(testutils.TestNamespace).Create(context.TODO(), role, v1.CreateOptions{})
		if err != nil {
			t.Fatalf("Error creating fake Role %s: %v", name, err)
		}
	}

	serviceAccounts := map[string]map[string]string{
		"existing-sa": nil,
		"platform-sa": {"team": "platform"},
		"marked-sa":   {"kor/used": "false"},
		"owned-sa":    nil,
	}
	for name, labels := range serviceAccounts {
		serviceAccount := testutils.CreateTestServiceAccount(testutils.TestNamespace, name, labels)
		if name == "owned-sa" {
			serviceAccount.OwnerReferences = []v1.OwnerReference{{APIVersion: "v1", Kind: "Pod", Name: "owner", UID: "owner-uid"}}
		}
		_, err = clientset.CoreV1().ServiceAccounts(testutils.TestNamespace).Create(context.TODO(), serviceAccount, v1.CreateOptions{})
		if err != nil {
			t.Fatalf("Error creating fake ServiceAccount %s: %v", name, err)
		}
	}

	roleBindings := []struct {
		name           string
		roleRef        *rbacv1.RoleRef
		serviceAccount string
	}{
		{"to-excepted-cluster-role", testutils.CreateTestRoleRefForClusterRole("edit"), "existing-sa"},
		{"to-filtered-role", testutils.CreateTestRoleRef("platform-role"), "existing-sa"},
		{"to-marked-role", testutils.CreateTestRoleRef("marked-role"), "existing-sa"},
		{"to-unlabeled-role", testutils.CreateTestRoleRef("existing-role"), "existing-sa"},
		{"to-owned-role", testutils.CreateTestRoleRef("owned-role"), "existing-sa"},
		{"to-filtered-sa", testutils.CreateTestRoleRef("existing-role"), "platform-sa"},
		{"to-marked-sa", testutils.CreateTestRoleRef("existing-role"), "marked-sa"},
		{"to-owned-sa", testutils.CreateTestRoleRef("existing-role"), "owned-sa"},
		{"to-missing-role", testutils.CreateTestRoleRef("missing-role"), "existing-sa"},
		{"to-missing-sa", testutils.CreateTestRoleRef("existing-role"), "missing-sa"},
	}
	for _, rb := range roleBindings {
		roleBinding := testutils.CreateTestRoleBinding(testutils.TestNamespace, rb.name, rb.serviceAccount, rb.roleRef)
		// Only the RoleBindings carry this label, so --include-labels selects them and none of the objects they reference.
		roleBinding.Labels = map[string]string{"app": "x"}
		_, err = clientset.RbacV1().RoleBindings(testutils.TestNamespace).Create(context.TODO(), roleBinding, v1.CreateOptions{})
		if err != nil {
			t.Fatalf("Error creating fake RoleBinding %s: %v", rb.name, err)
		}
	}

	expected := map[string]string{
		"to-missing-role": "RoleBinding references a non-existing Role",
		"to-missing-sa":   "RoleBinding references a non-existing ServiceAccount",
	}

	tests := []struct {
		name       string
		filterOpts *filters.Options
	}{
		{"no filters", &filters.Options{}},
		{"exclude labels", &filters.Options{ExcludeLabels: []string{"team=platform"}}},
		{"include labels", &filters.Options{IncludeLabels: "app=x"}},
		{"ignore owner references", &filters.Options{IgnoreOwnerReferences: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			unusedRoleBindings, err := processNamespaceRoleBindings(clientset, testutils.TestNamespace, testClusterRoleNames(t, clientset), tt.filterOpts, common.Opts{})
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}

			got := make(map[string]string, len(unusedRoleBindings))
			for _, rb := range unusedRoleBindings {
				got[rb.Name] = rb.Reason
			}
			if !reflect.DeepEqual(got, expected) {
				t.Errorf("Expected unused role bindings %v, got %v", expected, got)
			}
		})
	}
}

func testClusterRoleNames(t *testing.T, clientset *fake.Clientset) sets.Set[string] {
	t.Helper()
	names, err := existingClusterRoleNames(context.Background(), clientset)
	if err != nil {
		t.Fatalf("Error listing ClusterRoles: %v", err)
	}
	return names
}

func TestGetUnusedRoleBindingsListsClusterRolesOnce(t *testing.T) {
	clientset := fake.NewClientset()

	for _, ns := range []string{"namespace1", "namespace2", "namespace3"} {
		_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
			ObjectMeta: v1.ObjectMeta{Name: ns},
		}, v1.CreateOptions{})
		if err != nil {
			t.Fatalf("Error creating namespace %s: %v", ns, err)
		}
	}

	clusterRoleLists := 0
	clientset.PrependReactor("list", "clusterroles", func(clienttesting.Action) (bool, runtime.Object, error) {
		clusterRoleLists++
		return false, nil, nil
	})

	if _, err := GetUnusedRoleBindings(&filters.Options{}, clientset, "json", common.Opts{GroupBy: "namespace"}); err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if clusterRoleLists != 1 {
		t.Errorf("Expected ClusterRoles to be listed once for all namespaces, got %d lists", clusterRoleLists)
	}
}

func TestProcessNamespaceRoleBindingsWithoutSubjects(t *testing.T) {
	clientset := fake.NewClientset()

	_, err := clientset.RbacV1().Roles(testutils.TestNamespace).Create(context.TODO(), testutils.CreateTestRole(testutils.TestNamespace, "existing-role", nil), v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake Role: %v", err)
	}

	roleBindings := map[string]string{
		"no-subjects":              "existing-role",
		"no-subjects-missing-role": "missing-role",
	}
	for name, role := range roleBindings {
		roleBinding := testutils.CreateTestRoleBinding(testutils.TestNamespace, name, "unused", testutils.CreateTestRoleRef(role))
		roleBinding.Subjects = nil
		_, err = clientset.RbacV1().RoleBindings(testutils.TestNamespace).Create(context.TODO(), roleBinding, v1.CreateOptions{})
		if err != nil {
			t.Fatalf("Error creating fake RoleBinding %s: %v", name, err)
		}
	}

	unusedRoleBindings, err := processNamespaceRoleBindings(clientset, testutils.TestNamespace, testClusterRoleNames(t, clientset), &filters.Options{}, common.Opts{})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	got := make(map[string]string, len(unusedRoleBindings))
	for _, rb := range unusedRoleBindings {
		got[rb.Name] = rb.Reason
	}
	// A missing Role is reported first, as it is the more specific problem.
	expected := map[string]string{
		"no-subjects":              "RoleBinding has no subjects",
		"no-subjects-missing-role": "RoleBinding references a non-existing Role",
	}
	if !reflect.DeepEqual(got, expected) {
		t.Errorf("Expected unused role bindings %v, got %v", expected, got)
	}
}

func init() {
	scheme.Scheme = runtime.NewScheme()
	_ = appsv1.AddToScheme(scheme.Scheme)
}
