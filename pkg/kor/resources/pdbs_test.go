package resources

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	corev1 "k8s.io/api/core/v1"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/testutils"
)

var testNamespace2 = "test-namespace2"

func createTestPdbs(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()
	namespaces := []string{testutils.TestNamespace, testNamespace2}
	var err error

	for _, ns := range namespaces {
		_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
			ObjectMeta: v1.ObjectMeta{Name: ns},
		}, v1.CreateOptions{})

		if err != nil {
			t.Fatalf("Error creating namespace %s: %v", ns, err)
		}
	}

	appLabels1 := map[string]string{
		"app": "my-app",
	}

	appLabels2 := map[string]string{
		"unused-app": "my-unused-app",
	}

	// Empty selector
	appLabels3 := map[string]string{}

	pdb1 := testutils.CreateTestPdb(testutils.TestNamespace, "test-pdb1", appLabels1, testutils.AppLabels)
	_, err = clientset.PolicyV1().PodDisruptionBudgets(testutils.TestNamespace).Create(context.TODO(), pdb1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pdb", err)
	}

	pdb2 := testutils.CreateTestPdb(testutils.TestNamespace, "test-pdb2", appLabels1, testutils.AppLabels)
	_, err = clientset.PolicyV1().PodDisruptionBudgets(testutils.TestNamespace).Create(context.TODO(), pdb2, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pdb", err)
	}

	// Unused PDB - no matching templates / workloads
	pdb3 := testutils.CreateTestPdb(testutils.TestNamespace, "test-pdb3", appLabels2, testutils.AppLabels)
	_, err = clientset.PolicyV1().PodDisruptionBudgets(testutils.TestNamespace).Create(context.TODO(), pdb3, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pdb", err)
	}

	pdb4 := testutils.CreateTestPdb(testutils.TestNamespace, "test-pdb4", testutils.AppLabels, testutils.UsedLabels)
	_, err = clientset.PolicyV1().PodDisruptionBudgets(testutils.TestNamespace).Create(context.TODO(), pdb4, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pdb", err)
	}

	// Unused PDB - kor/used: false
	pdb5 := testutils.CreateTestPdb(testutils.TestNamespace, "test-pdb5", testutils.AppLabels, testutils.UnusedLabels)
	_, err = clientset.PolicyV1().PodDisruptionBudgets(testutils.TestNamespace).Create(context.TODO(), pdb5, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pdb", err)
	}

	pdb6 := testutils.CreateTestPdb(testutils.TestNamespace, "test-pdb6", appLabels3, testutils.AppLabels)
	_, err = clientset.PolicyV1().PodDisruptionBudgets(testutils.TestNamespace).Create(context.TODO(), pdb6, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pdb", err)
	}

	// Unused PDB - empty selector with 0 pods running
	pdb7 := testutils.CreateTestPdb(testNamespace2, "test-pdb7", appLabels3, testutils.AppLabels)
	_, err = clientset.PolicyV1().PodDisruptionBudgets(testNamespace2).Create(context.TODO(), pdb7, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pdb", err)
	}

	deployment1 := testutils.CreateTestDeployment(testutils.TestNamespace, "test-deployment2", 1, appLabels1)
	_, err = clientset.AppsV1().Deployments(testutils.TestNamespace).Create(context.TODO(), deployment1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake deployment: %v", err)
	}

	sts1 := testutils.CreateTestStatefulSet(testutils.TestNamespace, "test-sts2", 1, appLabels1)
	_, err = clientset.AppsV1().StatefulSets(testutils.TestNamespace).Create(context.TODO(), sts1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "StatefulSet", err)
	}

	pod1 := testutils.CreateTestPod(testutils.TestNamespace, "test-arbitrary-pod", "", nil, appLabels1)
	_, err = clientset.CoreV1().Pods(testutils.TestNamespace).Create(context.TODO(), pod1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pod", err)
	}

	return clientset
}

func TestProcessNamespacePdbs(t *testing.T) {
	clientset := createTestPdbs(t)
	namespaces := []string{testutils.TestNamespace, testNamespace2}
	expectedUnusedPdbs := []string{"test-pdb3", "test-pdb5", "test-pdb7"}
	totalUnusedPdbs := []core.ResourceInfo{}

	for _, ns := range namespaces {
		unusedPdbs, err := processNamespacePdbs(clientset, ns, &filters.Options{}, common.Opts{})
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}

		totalUnusedPdbs = append(totalUnusedPdbs, unusedPdbs...)
	}

	if len(totalUnusedPdbs) != len(expectedUnusedPdbs) {
		t.Errorf("Expected %d unused pdbs, got %d", len(expectedUnusedPdbs), len(totalUnusedPdbs))
	}

	for i, expected := range expectedUnusedPdbs {
		if totalUnusedPdbs[i].Name != expected {
			t.Errorf("Expected '%s' in unused pdbs, got '%s'", expected, totalUnusedPdbs[i].Name)
		}
	}
}

func TestProcessNamespacePdbsMatchExpressions(t *testing.T) {
	for _, withRunningPod := range []bool{false, true} {
		t.Run(fmt.Sprintf("running pod %t", withRunningPod), func(t *testing.T) {
			clientset := fake.NewClientset()

			// Scaled to zero, so only its pod template can match a selector
			deployment := testutils.CreateTestDeployment(testutils.TestNamespace, "test-deployment", 0, map[string]string{"app": "my-app"})
			_, err := clientset.AppsV1().Deployments(testutils.TestNamespace).Create(context.TODO(), deployment, v1.CreateOptions{})
			if err != nil {
				t.Fatalf("Error creating fake deployment: %v", err)
			}

			if withRunningPod {
				pod := testutils.CreateTestPod(testutils.TestNamespace, "test-other-pod", "", nil, map[string]string{"app": "other"})
				_, err = clientset.CoreV1().Pods(testutils.TestNamespace).Create(context.TODO(), pod, v1.CreateOptions{})
				if err != nil {
					t.Fatalf("Error creating fake pod: %v", err)
				}
			}

			for name, app := range map[string]string{"test-pdb-used": "my-app", "test-pdb-unused": "missing-app"} {
				pdb := testutils.CreateTestPdb(testutils.TestNamespace, name, nil, testutils.AppLabels)
				pdb.Spec.Selector.MatchExpressions = []v1.LabelSelectorRequirement{
					{Key: "app", Operator: v1.LabelSelectorOpIn, Values: []string{app}},
				}
				_, err = clientset.PolicyV1().PodDisruptionBudgets(testutils.TestNamespace).Create(context.TODO(), pdb, v1.CreateOptions{})
				if err != nil {
					t.Fatalf("Error creating fake pdb: %v", err)
				}
			}

			unusedPdbs, err := processNamespacePdbs(clientset, testutils.TestNamespace, &filters.Options{}, common.Opts{})
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}

			expected := []core.ResourceInfo{{Name: "test-pdb-unused", Reason: "Pdb is not referencing any deployments, statefulsets or pods"}}
			if !reflect.DeepEqual(unusedPdbs, expected) {
				t.Errorf("Expected %v, got %v", expected, unusedPdbs)
			}
		})
	}
}

func TestProcessNamespacePdbsNilSelector(t *testing.T) {
	for _, withRunningPod := range []bool{false, true} {
		t.Run(fmt.Sprintf("running pod %t", withRunningPod), func(t *testing.T) {
			clientset := fake.NewClientset()

			if withRunningPod {
				pod := testutils.CreateTestPod(testutils.TestNamespace, "test-pod", "", nil, testutils.AppLabels)
				_, err := clientset.CoreV1().Pods(testutils.TestNamespace).Create(context.TODO(), pod, v1.CreateOptions{})
				if err != nil {
					t.Fatalf("Error creating fake pod: %v", err)
				}
			}

			pdb := testutils.CreateTestPdb(testutils.TestNamespace, "test-pdb", nil, testutils.AppLabels)
			pdb.Spec.Selector = nil
			_, err := clientset.PolicyV1().PodDisruptionBudgets(testutils.TestNamespace).Create(context.TODO(), pdb, v1.CreateOptions{})
			if err != nil {
				t.Fatalf("Error creating fake pdb: %v", err)
			}

			unusedPdbs, err := processNamespacePdbs(clientset, testutils.TestNamespace, &filters.Options{}, common.Opts{})
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}

			expected := []core.ResourceInfo{{Name: "test-pdb", Reason: "Pdb has no selector, so it matches no pods"}}
			if !reflect.DeepEqual(unusedPdbs, expected) {
				t.Errorf("Expected %v, got %v", expected, unusedPdbs)
			}
		})
	}
}

func TestGetUnusedPdbsStructured(t *testing.T) {
	clientset := createTestPdbs(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedPdbs(&filters.Options{}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedPdbsStructured: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		testutils.TestNamespace: {
			"Pdb": {
				"test-pdb3",
				"test-pdb5",
			},
		},
		testNamespace2: {
			"Pdb": {
				"test-pdb7",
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

func TestFilterOwnerReferencedPdbs(t *testing.T) {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testutils.TestNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testutils.TestNamespace, err)
	}

	// Create two PDBs - one owned by another resource, one standalone
	// PDB owned by another resource
	ownedPdb := testutils.CreateTestPdb(testutils.TestNamespace, "owned-pdb", testutils.AppLabels, testutils.AppLabels)
	// Add owner reference to another resource
	ownedPdb.OwnerReferences = []v1.OwnerReference{
		{
			Kind: "Application",
			Name: "test-application",
		},
	}

	// Standalone PDB
	standalonePdb := testutils.CreateTestPdb(testutils.TestNamespace, "standalone-pdb", testutils.AppLabels, testutils.AppLabels)

	_, err = clientset.PolicyV1().PodDisruptionBudgets(testutils.TestNamespace).Create(context.TODO(), ownedPdb, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake PDB: %v", err)
	}

	_, err = clientset.PolicyV1().PodDisruptionBudgets(testutils.TestNamespace).Create(context.TODO(), standalonePdb, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake PDB: %v", err)
	}

	// Test without filter - should return both
	filterOptsNoSkip := &filters.Options{IgnoreOwnerReferences: false}
	unusedWithoutFilter, err := processNamespacePdbs(clientset, testutils.TestNamespace, filterOptsNoSkip, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused PDBs: %v", err)
	}

	if len(unusedWithoutFilter) != 2 {
		t.Errorf("Expected 2 unused PDB objects without filter, got %d", len(unusedWithoutFilter))
	}

	// Test with filter - should return only standalone
	filterOptsWithSkip := &filters.Options{IgnoreOwnerReferences: true}
	unusedWithFilter, err := processNamespacePdbs(clientset, testutils.TestNamespace, filterOptsWithSkip, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused PDBs: %v", err)
	}

	if len(unusedWithFilter) != 1 {
		t.Errorf("Expected 1 unused PDB object with filter, got %d", len(unusedWithFilter))
	}

	if unusedWithFilter[0].Name != "standalone-pdb" {
		t.Errorf("Expected standalone-pdb to be unused, got %s", unusedWithFilter[0].Name)
	}
}
