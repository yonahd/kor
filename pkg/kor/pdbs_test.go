package kor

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
	"github.com/yonahd/kor/pkg/filters"
)

var testNamespace2 = "test-namespace2"

func createTestPDBs(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()
	namespaces := []string{testNamespace, testNamespace2}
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

	pdb1 := CreateTestPDB(testNamespace, "test-pdb1", appLabels1, AppLabels)
	_, err = clientset.PolicyV1().PodDisruptionBudgets(testNamespace).Create(context.TODO(), pdb1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pdb", err)
	}

	pdb2 := CreateTestPDB(testNamespace, "test-pdb2", appLabels1, AppLabels)
	_, err = clientset.PolicyV1().PodDisruptionBudgets(testNamespace).Create(context.TODO(), pdb2, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pdb", err)
	}

	// Unused PDB - no matching templates / workloads
	pdb3 := CreateTestPDB(testNamespace, "test-pdb3", appLabels2, AppLabels)
	_, err = clientset.PolicyV1().PodDisruptionBudgets(testNamespace).Create(context.TODO(), pdb3, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pdb", err)
	}

	pdb4 := CreateTestPDB(testNamespace, "test-pdb4", AppLabels, UsedLabels)
	_, err = clientset.PolicyV1().PodDisruptionBudgets(testNamespace).Create(context.TODO(), pdb4, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pdb", err)
	}

	// Unused PDB - kor/used: false
	pdb5 := CreateTestPDB(testNamespace, "test-pdb5", AppLabels, UnusedLabels)
	_, err = clientset.PolicyV1().PodDisruptionBudgets(testNamespace).Create(context.TODO(), pdb5, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pdb", err)
	}

	pdb6 := CreateTestPDB(testNamespace, "test-pdb6", appLabels3, AppLabels)
	_, err = clientset.PolicyV1().PodDisruptionBudgets(testNamespace).Create(context.TODO(), pdb6, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pdb", err)
	}

	// Unused PDB - empty selector with 0 Pods running
	pdb7 := CreateTestPDB(testNamespace2, "test-pdb7", appLabels3, AppLabels)
	_, err = clientset.PolicyV1().PodDisruptionBudgets(testNamespace2).Create(context.TODO(), pdb7, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pdb", err)
	}

	deployment1 := CreateTestDeployment(testNamespace, "test-deployment2", 1, appLabels1)
	_, err = clientset.AppsV1().Deployments(testNamespace).Create(context.TODO(), deployment1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake Deployment: %v", err)
	}

	sts1 := CreateTestStatefulSet(testNamespace, "test-sts2", 1, appLabels1)
	_, err = clientset.AppsV1().StatefulSets(testNamespace).Create(context.TODO(), sts1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "StatefulSet", err)
	}

	pod1 := CreateTestPod(testNamespace, "test-arbitrary-pod", "", nil, appLabels1)
	_, err = clientset.CoreV1().Pods(testNamespace).Create(context.TODO(), pod1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "Pod", err)
	}

	return clientset
}

func TestProcessNamespacePDBs(t *testing.T) {
	clientset := createTestPDBs(t)
	namespaces := []string{testNamespace, testNamespace2}
	expectedUnusedPDBs := []string{"test-pdb3", "test-pdb5", "test-pdb7"}
	totalUnusedPDBs := []ResourceInfo{}

	for _, ns := range namespaces {
		unusedPDBs, err := processNamespacePDBs(clientset, ns, &filters.Options{}, common.Opts{})
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}

		totalUnusedPDBs = append(totalUnusedPDBs, unusedPDBs...)
	}

	if len(totalUnusedPDBs) != len(expectedUnusedPDBs) {
		t.Errorf("Expected %d unused PDBs, got %d", len(expectedUnusedPDBs), len(totalUnusedPDBs))
	}

	for i, expected := range expectedUnusedPDBs {
		if totalUnusedPDBs[i].Name != expected {
			t.Errorf("Expected '%s' in unused PDBs, got '%s'", expected, totalUnusedPDBs[i].Name)
		}
	}
}

func TestProcessNamespacePDBsMatchExpressions(t *testing.T) {
	for _, withRunningPod := range []bool{false, true} {
		t.Run(fmt.Sprintf("running Pod %t", withRunningPod), func(t *testing.T) {
			clientset := fake.NewClientset()

			// Scaled to zero, so only its Pod template can match a selector
			deployment := CreateTestDeployment(testNamespace, "test-deployment", 0, map[string]string{"app": "my-app"})
			_, err := clientset.AppsV1().Deployments(testNamespace).Create(context.TODO(), deployment, v1.CreateOptions{})
			if err != nil {
				t.Fatalf("Error creating fake Deployment: %v", err)
			}

			if withRunningPod {
				pod := CreateTestPod(testNamespace, "test-other-pod", "", nil, map[string]string{"app": "other"})
				_, err = clientset.CoreV1().Pods(testNamespace).Create(context.TODO(), pod, v1.CreateOptions{})
				if err != nil {
					t.Fatalf("Error creating fake Pod: %v", err)
				}
			}

			for name, app := range map[string]string{"test-pdb-used": "my-app", "test-pdb-unused": "missing-app"} {
				pdb := CreateTestPDB(testNamespace, name, nil, AppLabels)
				pdb.Spec.Selector.MatchExpressions = []v1.LabelSelectorRequirement{
					{Key: "app", Operator: v1.LabelSelectorOpIn, Values: []string{app}},
				}
				_, err = clientset.PolicyV1().PodDisruptionBudgets(testNamespace).Create(context.TODO(), pdb, v1.CreateOptions{})
				if err != nil {
					t.Fatalf("Error creating fake PDB: %v", err)
				}
			}

			unusedPDBs, err := processNamespacePDBs(clientset, testNamespace, &filters.Options{}, common.Opts{})
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}

			expected := []ResourceInfo{{Name: "test-pdb-unused", Reason: "PDB is not referencing any Deployments, StatefulSets or Pods"}}
			if !reflect.DeepEqual(unusedPDBs, expected) {
				t.Errorf("Expected %v, got %v", expected, unusedPDBs)
			}
		})
	}
}

func TestProcessNamespacePDBsNilSelector(t *testing.T) {
	for _, withRunningPod := range []bool{false, true} {
		t.Run(fmt.Sprintf("running Pod %t", withRunningPod), func(t *testing.T) {
			clientset := fake.NewClientset()

			if withRunningPod {
				pod := CreateTestPod(testNamespace, "test-pod", "", nil, AppLabels)
				_, err := clientset.CoreV1().Pods(testNamespace).Create(context.TODO(), pod, v1.CreateOptions{})
				if err != nil {
					t.Fatalf("Error creating fake Pod: %v", err)
				}
			}

			pdb := CreateTestPDB(testNamespace, "test-pdb", nil, AppLabels)
			pdb.Spec.Selector = nil
			_, err := clientset.PolicyV1().PodDisruptionBudgets(testNamespace).Create(context.TODO(), pdb, v1.CreateOptions{})
			if err != nil {
				t.Fatalf("Error creating fake PDB: %v", err)
			}

			unusedPDBs, err := processNamespacePDBs(clientset, testNamespace, &filters.Options{}, common.Opts{})
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}

			expected := []ResourceInfo{{Name: "test-pdb", Reason: "PDB has no selector, so it matches no Pods"}}
			if !reflect.DeepEqual(unusedPDBs, expected) {
				t.Errorf("Expected %v, got %v", expected, unusedPDBs)
			}
		})
	}
}

func TestGetUnusedPDBsStructured(t *testing.T) {
	clientset := createTestPDBs(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedPDBs(&filters.Options{}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedPdbsStructured: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		testNamespace: {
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

func TestFilterOwnerReferencedPDBs(t *testing.T) {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testNamespace, err)
	}

	// Create two PDBs - one owned by another resource, one standalone
	// PDB owned by another resource
	ownedPDB := CreateTestPDB(testNamespace, "owned-pdb", AppLabels, AppLabels)
	// Add owner reference to another resource
	ownedPDB.OwnerReferences = []v1.OwnerReference{
		{
			Kind: "Application",
			Name: "test-application",
		},
	}

	// Standalone PDB
	standalonePDB := CreateTestPDB(testNamespace, "standalone-pdb", AppLabels, AppLabels)

	_, err = clientset.PolicyV1().PodDisruptionBudgets(testNamespace).Create(context.TODO(), ownedPDB, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake PDB: %v", err)
	}

	_, err = clientset.PolicyV1().PodDisruptionBudgets(testNamespace).Create(context.TODO(), standalonePDB, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake PDB: %v", err)
	}

	// Test without filter - should return both
	filterOptsNoSkip := &filters.Options{IgnoreOwnerReferences: false}
	unusedWithoutFilter, err := processNamespacePDBs(clientset, testNamespace, filterOptsNoSkip, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused PDBs: %v", err)
	}

	if len(unusedWithoutFilter) != 2 {
		t.Errorf("Expected 2 unused PDB objects without filter, got %d", len(unusedWithoutFilter))
	}

	// Test with filter - should return only standalone
	filterOptsWithSkip := &filters.Options{IgnoreOwnerReferences: true}
	unusedWithFilter, err := processNamespacePDBs(clientset, testNamespace, filterOptsWithSkip, common.Opts{})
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
