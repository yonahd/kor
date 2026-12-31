package kor

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"sort"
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

func createTestClusterRoles(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	var AggregatedLabels = map[string]string{"rbac.authorization.k8s.io/aggregate-to-test-clusterrole1": "true"}
	var matchLabels = v1.LabelSelector{
		MatchLabels: AggregatedLabels,
	}
	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testNamespace, err)
	}

	clusterRole1 := CreateTestClusterRole("test-clusterrole1", AppLabels)
	_, err = clientset.RbacV1().ClusterRoles().Create(context.TODO(), clusterRole1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ClusterRole", err)
	}

	clusterRole2 := CreateTestClusterRole("test-clusterrole2", AppLabels, matchLabels)
	_, err = clientset.RbacV1().ClusterRoles().Create(context.TODO(), clusterRole2, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ClusterRole", err)
	}

	clusterRole3 := CreateTestClusterRole("test-clusterrole3", AppLabels)
	_, err = clientset.RbacV1().ClusterRoles().Create(context.TODO(), clusterRole3, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Role", err)
	}

	clusterRole4 := CreateTestClusterRole("test-clusterrole4", UsedLabels)
	_, err = clientset.RbacV1().ClusterRoles().Create(context.TODO(), clusterRole4, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ClusterRole", err)
	}

	clusterRole5 := CreateTestClusterRole("test-clusterrole5", UnusedLabels)
	_, err = clientset.RbacV1().ClusterRoles().Create(context.TODO(), clusterRole5, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Role", err)
	}

	clusterRole6 := CreateTestClusterRole("test-clusterrole6", AggregatedLabels)
	_, err = clientset.RbacV1().ClusterRoles().Create(context.TODO(), clusterRole6, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Role", err)
	}

	testRoleRef2 := CreateTestRoleRefForClusterRole("test-clusterrole2")
	testClusterRoleBinding := CreateTestClusterRoleBindingRoleRef(testNamespace, "test-rb2", "test-sa", testRoleRef2)
	_, err = clientset.RbacV1().ClusterRoleBindings().Create(context.TODO(), testClusterRoleBinding, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Role", err)
	}

	testRoleRef3 := CreateTestRoleRefForClusterRole("test-clusterrole3")
	testRoleBinding := CreateTestRoleBinding(testNamespace, "test-rb", "test-sa", testRoleRef3)
	_, err = clientset.RbacV1().RoleBindings(testNamespace).Create(context.TODO(), testRoleBinding, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "ClusterRole", err)
	}

	// Binds a Role that has the name of an unused ClusterRole
	sameNameBinding := CreateTestRoleBinding(testNamespace, "test-rb-role", "test-sa", CreateTestRoleRef("test-clusterrole1"))
	_, err = clientset.RbacV1().RoleBindings(testNamespace).Create(context.TODO(), sameNameBinding, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "RoleBinding", err)
	}

	return clientset
}

func createTestClusterRolesWithOwnerReferences(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testNamespace, err)
	}

	// ClusterRole with ownerReferences (should be ignored when --ignore-owner-references is true)
	clusterRoleWithOwner := CreateTestClusterRole("test-clusterrole-with-owner", AppLabels)
	clusterRoleWithOwner.OwnerReferences = []v1.OwnerReference{
		{
			APIVersion: "rbac.authorization.k8s.io/v1",
			Kind:       "ClusterRoleBinding",
			Name:       "test-cluster-role-binding",
			UID:        "test-uid",
		},
	}
	_, err = clientset.RbacV1().ClusterRoles().Create(context.TODO(), clusterRoleWithOwner, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ClusterRole with ownerReferences: %v", err)
	}

	// ClusterRole without ownerReferences (should be included)
	clusterRoleWithoutOwner := CreateTestClusterRole("test-clusterrole-without-owner", AppLabels)
	_, err = clientset.RbacV1().ClusterRoles().Create(context.TODO(), clusterRoleWithoutOwner, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ClusterRole without ownerReferences: %v", err)
	}

	return clientset
}

func TestRetrieveUsedClusterRoles(t *testing.T) {
	clientset := createTestClusterRoles(t)

	usedClusterRoles, err := retrieveUsedClusterRoles(clientset, &filters.Options{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}
	if len(usedClusterRoles) != 3 {
		t.Errorf("Expected 3 used ClusterRole, got %d", len(usedClusterRoles))
	}

	expectedRoles := []string{
		"test-clusterrole2",
		"test-clusterrole3",
		"test-clusterrole6",
	}
	sort.Strings(usedClusterRoles)
	t.Log(usedClusterRoles)
	if !reflect.DeepEqual(usedClusterRoles, expectedRoles) {
		t.Errorf("Expected 'test-role3', 'test-role2', 'test-role6', got %s, %s, %s", usedClusterRoles[0], usedClusterRoles[1], usedClusterRoles[2])
	}
}

func TestRetrieveClusterRoleNames(t *testing.T) {
	clientset := createTestClusterRoles(t)
	allRoles, _, err := retrieveClusterRoleNames(clientset, &filters.Options{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}
	if len(allRoles) != 4 {
		t.Errorf("Expected 4 Roles, got %d", len(allRoles))
	}
}

func TestProcessClusterRoles(t *testing.T) {
	clientset := createTestClusterRoles(t)

	unusedClusterRoles, err := processClusterRoles(clientset, &filters.Options{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	if len(unusedClusterRoles) != 2 {
		t.Errorf("Expected 2 unused Role, got %d", len(unusedClusterRoles))
	}

	if unusedClusterRoles[0].Name != "test-clusterrole1" && unusedClusterRoles[1].Name != "test-clusterrole5" {
		t.Errorf("Expected 'test-clusterRole1', 'test-clusterRole5', got %s, %s", unusedClusterRoles[0], unusedClusterRoles[1])
	}
}

func TestClusterRolesWithIncludeLabels(t *testing.T) {
	labels := map[string]string{"app": "selected"}
	clientset := fake.NewClientset(
		CreateTestClusterRole("matching-unused", labels),
		CreateTestClusterRole("non-matching-unused", nil),
		CreateTestClusterRole("non-matching-marked", UnusedLabels),
		CreateTestClusterRole("matching-used", labels),
		CreateTestClusterRole("matching-aggregated", map[string]string{"app": "selected", "aggregate": "true"}),
		CreateTestClusterRole("non-matching-aggregator", nil, v1.LabelSelector{MatchLabels: map[string]string{"aggregate": "true"}}),
		CreateTestClusterRoleBindingRoleRef(testNamespace, "direct-binding", "test-sa", CreateTestRoleRefForClusterRole("matching-used")),
		CreateTestClusterRoleBindingRoleRef(testNamespace, "aggregator-binding", "test-sa", CreateTestRoleRefForClusterRole("non-matching-aggregator")),
	)
	filterOpts := &filters.Options{IncludeLabels: "app=selected"}

	unused, err := processClusterRoles(clientset, filterOpts)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if len(unused) != 1 || unused[0].Name != "matching-unused" {
		t.Errorf("Expected only matching-unused to be reported, got %v", unused)
	}

	opts := common.Opts{DeleteFlag: true, NoInteractive: true, GroupBy: "namespace"}
	if _, err := GetUnusedClusterRoles(filterOpts, clientset, "json", opts); err != nil {
		t.Fatalf("Error calling GetUnusedClusterRoles: %v", err)
	}
	remaining, err := clientset.RbacV1().ClusterRoles().List(context.TODO(), v1.ListOptions{})
	if err != nil {
		t.Fatalf("Error listing remaining ClusterRoles: %v", err)
	}
	var names []string
	for _, role := range remaining.Items {
		names = append(names, role.Name)
	}
	sort.Strings(names)
	expected := []string{"matching-aggregated", "matching-used", "non-matching-aggregator", "non-matching-marked", "non-matching-unused"}
	if !slices.Equal(names, expected) {
		t.Errorf("Expected remaining ClusterRoles %v, got %v", expected, names)
	}
}

func TestProcessClusterRolesWithOwnerReferences(t *testing.T) {
	clientset := createTestClusterRolesWithOwnerReferences(t)

	// Test with --ignore-owner-references=false (default behavior)
	unusedClusterRoles, err := processClusterRoles(clientset, &filters.Options{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	// Should include both ClusterRoles (with and without ownerReferences)
	if len(unusedClusterRoles) != 2 {
		t.Errorf("Expected 2 unused ClusterRoles, got %d", len(unusedClusterRoles))
	}

	// Test with --ignore-owner-references=true
	unusedClusterRoles, err = processClusterRoles(clientset, &filters.Options{IgnoreOwnerReferences: true})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	// Should only include ClusterRole without ownerReferences
	if len(unusedClusterRoles) != 1 {
		t.Errorf("Expected 1 unused ClusterRole when ignoring ownerReferences, got %d", len(unusedClusterRoles))
	}

	if unusedClusterRoles[0].Name != "test-clusterrole-without-owner" {
		t.Errorf("Expected 'test-clusterRole-without-owner', got %s", unusedClusterRoles[0].Name)
	}
}

func TestGetUnusedClusterRolesStructured(t *testing.T) {
	clientset := createTestClusterRoles(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedClusterRoles(&filters.Options{}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedRolesStructured: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		"": {
			"ClusterRole": {
				"test-clusterrole1",
				"test-clusterrole5",
			},
		},
	}

	var actualOutput map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actualOutput); err != nil {
		t.Fatalf("Error unmarshaling actual output: %v", err)
	}

	if !reflect.DeepEqual(expectedOutput, actualOutput) {
		t.Errorf("Expected output does not match \n actualOutput:\n %s \n expectedOutput:\n %s", actualOutput, expectedOutput)
	}
}

func TestGetUnusedClusterRolesStructuredWithOwnerReferences(t *testing.T) {
	clientset := createTestClusterRolesWithOwnerReferences(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	// Test with --ignore-owner-references=true
	output, err := GetUnusedClusterRoles(&filters.Options{IgnoreOwnerReferences: true}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedClusterRolesStructured: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		"": {
			"ClusterRole": {
				"test-clusterrole-without-owner",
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

func init() {
	scheme.Scheme = runtime.NewScheme()
	_ = appsv1.AddToScheme(scheme.Scheme)
}

// TestRetrieveUsedClusterRoles_NonBooleanAggregationLabel is a regression test
// for aggregated ClusterRoles whose aggregation label value is an arbitrary
// string (e.g. Emissary's "emissary-emissary-ingress-agent") rather than a
// boolean. Previously the scan parsed the label value as a bool and errored,
// aborting ClusterRole detection entirely on such clusters.
func TestRetrieveUsedClusterRoles_NonBooleanAggregationLabel(t *testing.T) {
	clientset := fake.NewClientset()

	if _, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testNamespace},
	}, v1.CreateOptions{}); err != nil {
		t.Fatalf("Error creating namespace %s: %v", testNamespace, err)
	}

	// Aggregation label with a non-boolean value, as shipped by Emissary/Ambassador.
	nonBoolLabel := map[string]string{"rbac.authorization.k8s.io/aggregate-to-emissary": "emissary-emissary-ingress-agent"}
	selector := v1.LabelSelector{MatchLabels: nonBoolLabel}

	// Aggregator ClusterRole selects the non-boolean label; it is "used" via a binding.
	aggregator := CreateTestClusterRole("emissary-aggregator", AppLabels, selector)
	if _, err := clientset.RbacV1().ClusterRoles().Create(context.TODO(), aggregator, v1.CreateOptions{}); err != nil {
		t.Fatalf("Error creating aggregator ClusterRole: %v", err)
	}
	// Member ClusterRole carries the matching non-boolean label.
	member := CreateTestClusterRole("emissary-member", nonBoolLabel)
	if _, err := clientset.RbacV1().ClusterRoles().Create(context.TODO(), member, v1.CreateOptions{}); err != nil {
		t.Fatalf("Error creating member ClusterRole: %v", err)
	}
	// Bind the aggregator so it lands in usedClusterRoles and the aggregation loop runs.
	ref := CreateTestRoleRefForClusterRole("emissary-aggregator")
	crb := CreateTestClusterRoleBindingRoleRef(testNamespace, "emissary-rb", "test-sa", ref)
	if _, err := clientset.RbacV1().ClusterRoleBindings().Create(context.TODO(), crb, v1.CreateOptions{}); err != nil {
		t.Fatalf("Error creating ClusterRoleBinding: %v", err)
	}

	used, err := retrieveUsedClusterRoles(clientset, &filters.Options{})
	if err != nil {
		t.Fatalf("non-boolean aggregation label must not error: %v", err)
	}
	if !slices.Contains(used, "emissary-member") {
		t.Errorf("expected aggregated 'emissary-member' to be marked used, got %v", used)
	}
}

func TestRetrieveUsedClusterRolesAggregation(t *testing.T) {
	label := func(name string) map[string]string { return map[string]string{"aggregate-to-" + name: "true"} }
	selector := func(name string) v1.LabelSelector { return v1.LabelSelector{MatchLabels: label(name)} }

	tests := []struct {
		name         string
		clusterRoles []*rbacv1.ClusterRole
		expected     []string
	}{
		{
			// Like the default admin, edit and view ClusterRoles, with custom rules added to view.
			name: "through other aggregated ClusterRoles",
			clusterRoles: []*rbacv1.ClusterRole{
				CreateTestClusterRole("a-custom", label("view")),
				CreateTestClusterRole("b-view", label("edit"), selector("view")),
				CreateTestClusterRole("c-edit", label("bound"), selector("edit")),
				CreateTestClusterRole("bound", nil, selector("bound")),
				CreateTestClusterRole("unrelated", label("something-else")),
			},
			expected: []string{"a-custom", "b-view", "bound", "c-edit"},
		},
		{
			name: "selected by matchExpressions",
			clusterRoles: []*rbacv1.ClusterRole{
				CreateTestClusterRole("bound", nil, v1.LabelSelector{MatchExpressions: []v1.LabelSelectorRequirement{
					{Key: "aggregate-to-bound", Operator: v1.LabelSelectorOpExists},
				}}),
				CreateTestClusterRole("member", label("bound")),
				CreateTestClusterRole("unrelated", label("something-else")),
			},
			expected: []string{"bound", "member"},
		},
		{
			name: "all labels of a selector have to match",
			clusterRoles: []*rbacv1.ClusterRole{
				CreateTestClusterRole("bound", nil, v1.LabelSelector{MatchLabels: map[string]string{"team": "a", "tier": "db"}}),
				CreateTestClusterRole("member", map[string]string{"team": "a", "tier": "db"}),
				CreateTestClusterRole("same-team-only", map[string]string{"team": "a"}),
			},
			expected: []string{"bound", "member"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			objects := []runtime.Object{
				CreateTestClusterRoleBindingRoleRef(testNamespace, "test-crb", "test-sa", CreateTestRoleRefForClusterRole("bound")),
			}
			for _, clusterRole := range tt.clusterRoles {
				objects = append(objects, clusterRole)
			}

			used, err := retrieveUsedClusterRoles(fake.NewClientset(objects...), &filters.Options{})
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}
			slices.Sort(used)
			if !slices.Equal(used, tt.expected) {
				t.Errorf("Expected used ClusterRoles %v, got %v", tt.expected, used)
			}
		})
	}
}
