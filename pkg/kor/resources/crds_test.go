package resources

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-api/pkg/apis/apiextensions/v1"
	apiextensionsfake "k8s.io/apiextensions-api/pkg/client/clientset/clientset/fake"
	"k8s.io/apiextensions-apiserver/pkg/apis/apiextensions"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/testutils"
)

func TestProcessCrds(t *testing.T) {
	apiExtClient, dynamicClient := testutils.CreateTestCRDs(t)

	filterOpts := &filters.Options{}
	unusedCRDs, err := processCrds(apiExtClient, dynamicClient, filterOpts)
	if err != nil {
		t.Fatalf("Error processing CRDs: %v", err)
	}

	// We expect all 3 CRDs to be detected as unused (no instances)
	// But the CRD with no served version should be skipped
	// So we should have 2 unused CRDs
	expectedCount := 2
	if len(unusedCRDs) != expectedCount {
		t.Errorf("Expected %d unused CRDs, got %d", expectedCount, len(unusedCRDs))
		for _, crd := range unusedCRDs {
			t.Logf("Unused CRD: %s - %s", crd.Name, crd.Reason)
		}
	}

	// Verify the CRDs are the ones we expect
	expectedCRDNames := map[string]bool{
		"testresources.example.com":  true,
		"multiresources.example.com": true,
	}

	for _, crd := range unusedCRDs {
		if !expectedCRDNames[crd.Name] {
			t.Errorf("Unexpected CRD in results: %s", crd.Name)
		}
		if crd.Reason != "CRD has no instances" {
			t.Errorf("Expected reason 'CRD has no instances' for %s, got: %s", crd.Name, crd.Reason)
		}
	}
}

func init() {
	// Internal types (REQUIRED for fake client)
	if err := apiextensions.AddToScheme(clientgoscheme.Scheme); err != nil {
		panic(err)
	}

	// External v1 types
	if err := apiextensionsv1.AddToScheme(clientgoscheme.Scheme); err != nil {
		panic(err)
	}
}

func TestGetUnusedCrds(t *testing.T) {
	apiExtClient, dynamicClient := testutils.CreateTestCRDs(t)

	opts := common.Opts{GroupBy: "namespace"}
	output, err := GetUnusedCrds(&filters.Options{}, apiExtClient, dynamicClient, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedCrds: %v", err)
	}

	var actual map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actual); err != nil {
		t.Fatalf("Error unmarshaling output: %v", err)
	}

	crds := actual[""]["Crd"]
	if len(crds) != 2 {
		t.Errorf("Expected 2 unused CRDs, got %v", crds)
	}

	if !core.Contains(crds, "testresources.example.com") {
		t.Errorf("Expected testresources.example.com in unused CRDs, got %v", crds)
	}
	if !core.Contains(crds, "multiresources.example.com") {
		t.Errorf("Expected multiresources.example.com in unused CRDs, got %v", crds)
	}
}

func TestGetUnusedCrdsGroupByResource(t *testing.T) {
	apiExtClient, dynamicClient := testutils.CreateTestCRDs(t)
	core.ResourceKindList = map[string]core.ResourceKind{
		"crd": {Plural: "crds"},
	}

	opts := common.Opts{GroupBy: "resource"}
	output, err := GetUnusedCrds(&filters.Options{}, apiExtClient, dynamicClient, "table", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedCrds: %v", err)
	}

	for _, expected := range []string{"Unused crds", "testresources.example.com", "multiresources.example.com"} {
		if !strings.Contains(output, expected) {
			t.Errorf("Expected output to contain %q, got %s", expected, output)
		}
	}
}

func TestProcessCrdsPendingDeletion(t *testing.T) {
	crd := &apiextensionsv1.CustomResourceDefinition{ObjectMeta: metav1.ObjectMeta{
		Name:              "testresources.example.com",
		Finalizers:        []string{"example.com/finalizer"},
		DeletionTimestamp: &metav1.Time{Time: time.Now()},
	}}

	result, err := processCrds(apiextensionsfake.NewClientset(crd), dynamicfake.NewSimpleDynamicClient(runtime.NewScheme()), &filters.Options{})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	expected := []core.ResourceInfo{{Name: crd.Name, Reason: core.PendingDeletionReason}}
	if !slices.Equal(result, expected) {
		t.Errorf("Expected %v, got %v", expected, result)
	}
}
