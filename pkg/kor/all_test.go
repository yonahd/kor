package kor

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/testutils"
)

func createTestNonNamespacedResources(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset(testutils.CreateTestReadyNode("test-node"))

	pv := testutils.CreateTestPv("test-pv", "Available", testutils.AppLabels, "test-sc1")
	_, err := clientset.CoreV1().PersistentVolumes().Create(context.TODO(), pv, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake PV: %v", err)
	}

	clusterRole := testutils.CreateTestClusterRole("test-cluster-role", testutils.AppLabels)
	_, err = clientset.RbacV1().ClusterRoles().Create(context.TODO(), clusterRole, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ClusterRole: %v", err)
	}

	storageClass := testutils.CreateTestStorageClass("test-sc", "kor.com")
	_, err = clientset.StorageV1().StorageClasses().Create(context.TODO(), storageClass, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake StorageClass: %v", err)
	}

	priorityClass := testutils.CreateTestPriorityClass("test-pc", 1000)
	_, err = clientset.SchedulingV1().PriorityClasses().Create(context.TODO(), priorityClass, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake PriorityClass: %v", err)
	}

	return clientset
}

func createLonelyTestNamespace(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{Name: testutils.TestNamespace},
	}, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testutils.TestNamespace, err)
	}

	return clientset
}

func TestGetUnusedAllNamespacedGroupByNamespace(t *testing.T) {
	clientset := createTestMultiResources(t)

	opts := common.Opts{GroupBy: "namespace"}
	output, err := GetUnusedAllNamespaced(&filters.Options{}, clientset, testutils.CreateTestServiceMonitorClient(), "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedAllNamespaced: %v", err)
	}

	var actual map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actual); err != nil {
		t.Fatalf("Error unmarshaling output: %v", err)
	}

	configMaps := actual[testutils.TestNamespace]["ConfigMap"]
	if !core.Contains(configMaps, "configmap-1") {
		t.Errorf("Expected configmap-1 in output, got %v", configMaps)
	}
	deployments := actual[testutils.TestNamespace]["Deployment"]
	if !core.Contains(deployments, "test-deployment1") {
		t.Errorf("Expected test-deployment1 in output, got %v", deployments)
	}
}

func TestGetUnusedAllNamespacedGroupByResource(t *testing.T) {
	clientset := createTestMultiResources(t)

	opts := common.Opts{GroupBy: "resource"}
	output, err := GetUnusedAllNamespaced(&filters.Options{}, clientset, testutils.CreateTestServiceMonitorClient(), "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedAllNamespaced: %v", err)
	}

	var actual map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actual); err != nil {
		t.Fatalf("Error unmarshaling output: %v", err)
	}

	namespaces := actual["ConfigMap"]
	if !core.Contains(namespaces[testutils.TestNamespace], "configmap-1") {
		t.Errorf("Expected configmap-1 in output, got %v", namespaces)
	}
}

func TestGetUnusedAllNamespacedTable(t *testing.T) {
	clientset := createTestMultiResources(t)

	opts := common.Opts{GroupBy: "namespace"}
	output, err := GetUnusedAllNamespaced(&filters.Options{}, clientset, testutils.CreateTestServiceMonitorClient(), "table", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedAllNamespaced: %v", err)
	}

	for _, expected := range []string{"Unused resources in namespace", "configmap-1", "test-deployment1"} {
		if !strings.Contains(output, expected) {
			t.Errorf("Expected output to contain %q, got %s", expected, output)
		}
	}
}

func TestGetUnusedAllNamespacedTableGroupByResource(t *testing.T) {
	clientset := createTestMultiResources(t)

	opts := common.Opts{GroupBy: "resource"}
	output, err := GetUnusedAllNamespaced(&filters.Options{}, clientset, testutils.CreateTestServiceMonitorClient(), "table", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedAllNamespaced: %v", err)
	}

	for _, expected := range []string{"Unused configmaps", "configmap-1"} {
		if !strings.Contains(output, expected) {
			t.Errorf("Expected output to contain %q, got %s", expected, output)
		}
	}
}

func TestGetUnusedAllNamespacedYAML(t *testing.T) {
	clientset := createTestMultiResources(t)

	opts := common.Opts{GroupBy: "namespace"}
	output, err := GetUnusedAllNamespaced(&filters.Options{}, clientset, testutils.CreateTestServiceMonitorClient(), "yaml", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedAllNamespaced: %v", err)
	}

	if !strings.Contains(output, "test-namespace:") {
		t.Errorf("Expected test-namespace in yaml output, got %s", output)
	}
}

func TestGetUnusedAllNamespacedEmptyNamespace(t *testing.T) {
	clientset := createLonelyTestNamespace(t)

	opts := common.Opts{GroupBy: "namespace", Verbose: true}
	output, err := GetUnusedAllNamespaced(&filters.Options{}, clientset, testutils.CreateTestServiceMonitorClient(), "table", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedAllNamespaced: %v", err)
	}

	if !strings.Contains(output, "No unused resources found in the namespace") {
		t.Errorf("Expected verbose empty message, got %s", output)
	}
}

func TestGetUnusedAllNonNamespaced(t *testing.T) {
	clientset := createTestNonNamespacedResources(t)
	apiExtClient, dynamicClient := testutils.CreateTestCRDs(t)

	opts := common.Opts{GroupBy: "namespace"}
	output, err := GetUnusedAllNonNamespaced(&filters.Options{}, clientset, apiExtClient, dynamicClient, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedAllNonNamespaced: %v", err)
	}

	var actual map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actual); err != nil {
		t.Fatalf("Error unmarshaling output: %v", err)
	}

	nonNamespaced := actual[""]
	if !core.Contains(nonNamespaced["Pv"], "test-pv") {
		t.Errorf("Expected test-pv in output, got %v", nonNamespaced["Pv"])
	}
	if !core.Contains(nonNamespaced["ClusterRole"], "test-cluster-role") {
		t.Errorf("Expected test-cluster-role in output, got %v", nonNamespaced["ClusterRole"])
	}
	if !core.Contains(nonNamespaced["StorageClass"], "test-sc") {
		t.Errorf("Expected test-sc in output, got %v", nonNamespaced["StorageClass"])
	}
	if !core.Contains(nonNamespaced["PriorityClass"], "test-pc") {
		t.Errorf("Expected test-pc in output, got %v", nonNamespaced["PriorityClass"])
	}
	if len(nonNamespaced["Crd"]) != 2 {
		t.Errorf("Expected 2 unused CRDs, got %v", nonNamespaced["Crd"])
	}
}

func TestGetUnusedAllNonNamespacedDelete(t *testing.T) {
	clientset := createTestNonNamespacedResources(t)
	apiExtClient, dynamicClient := testutils.CreateTestCRDs(t)

	opts := common.Opts{GroupBy: "namespace", DeleteFlag: true, NoInteractive: true}
	output, err := GetUnusedAllNonNamespaced(&filters.Options{}, clientset, apiExtClient, dynamicClient, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedAllNonNamespaced: %v", err)
	}

	var actual map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actual); err != nil {
		t.Fatalf("Error unmarshaling output: %v", err)
	}

	nonNamespaced := actual[""]
	for resourceType, name := range map[string]string{
		"Pv":            "test-pv",
		"ClusterRole":   "test-cluster-role",
		"StorageClass":  "test-sc",
		"PriorityClass": "test-pc",
	} {
		if !core.Contains(nonNamespaced[resourceType], name+"-DELETED") {
			t.Errorf("Expected %s-DELETED in %s output, got %v", name, resourceType, nonNamespaced[resourceType])
		}
	}
	if !core.Contains(nonNamespaced["Node"], "test-node") {
		t.Errorf("Expected test-node in output, got %v", nonNamespaced["Node"])
	}
	if _, err := clientset.CoreV1().Nodes().Get(context.TODO(), "test-node", metav1.GetOptions{}); err != nil {
		t.Errorf("Expected test-node to remain, got %v", err)
	}

	if _, err := clientset.CoreV1().PersistentVolumes().Get(context.TODO(), "test-pv", metav1.GetOptions{}); !errors.IsNotFound(err) {
		t.Errorf("Expected test-pv to be deleted, got %v", err)
	}
	if _, err := clientset.RbacV1().ClusterRoles().Get(context.TODO(), "test-cluster-role", metav1.GetOptions{}); !errors.IsNotFound(err) {
		t.Errorf("Expected test-cluster-role to be deleted, got %v", err)
	}
	if _, err := clientset.StorageV1().StorageClasses().Get(context.TODO(), "test-sc", metav1.GetOptions{}); !errors.IsNotFound(err) {
		t.Errorf("Expected test-sc to be deleted, got %v", err)
	}
	if _, err := clientset.SchedulingV1().PriorityClasses().Get(context.TODO(), "test-pc", metav1.GetOptions{}); !errors.IsNotFound(err) {
		t.Errorf("Expected test-pc to be deleted, got %v", err)
	}

	// CRDs cannot be deleted, so they are reported as they were found
	if len(nonNamespaced["Crd"]) != 2 {
		t.Errorf("Expected 2 unused CRDs, got %v", nonNamespaced["Crd"])
	}
	for _, name := range nonNamespaced["Crd"] {
		if strings.HasSuffix(name, "-DELETED") {
			t.Errorf("Expected CRD %s not to be marked deleted", name)
		}
	}
}

func TestGetUnusedAllNonNamespacedGroupByResource(t *testing.T) {
	clientset := createTestNonNamespacedResources(t)
	apiExtClient, dynamicClient := testutils.CreateTestCRDs(t)

	opts := common.Opts{GroupBy: "resource"}
	output, err := GetUnusedAllNonNamespaced(&filters.Options{}, clientset, apiExtClient, dynamicClient, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedAllNonNamespaced: %v", err)
	}

	var actual map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actual); err != nil {
		t.Fatalf("Error unmarshaling output: %v", err)
	}

	if !core.Contains(actual["Pv"][""], "test-pv") {
		t.Errorf("Expected test-pv in output, got %v", actual["Pv"])
	}
	if !core.Contains(actual["ClusterRole"][""], "test-cluster-role") {
		t.Errorf("Expected test-cluster-role in output, got %v", actual["ClusterRole"])
	}
}

func createTestAllClientset(t *testing.T) *fake.Clientset {
	clientset := createTestMultiResources(t)

	if _, err := clientset.CoreV1().Nodes().Create(context.TODO(), testutils.CreateTestReadyNode("test-node"), metav1.CreateOptions{}); err != nil {
		t.Fatalf("Error creating fake Node: %v", err)
	}

	_, err := clientset.CoreV1().PersistentVolumes().Create(context.TODO(), testutils.CreateTestPv("test-pv", "Available", testutils.AppLabels, "test-sc1"), metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake PV: %v", err)
	}

	_, err = clientset.RbacV1().ClusterRoles().Create(context.TODO(), testutils.CreateTestClusterRole("test-cluster-role", testutils.AppLabels), metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ClusterRole: %v", err)
	}

	_, err = clientset.StorageV1().StorageClasses().Create(context.TODO(), testutils.CreateTestStorageClass("test-sc", "kor.com"), metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake StorageClass: %v", err)
	}

	_, err = clientset.SchedulingV1().PriorityClasses().Create(context.TODO(), testutils.CreateTestPriorityClass("test-pc", 1000), metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake PriorityClass: %v", err)
	}

	return clientset
}

func TestGetUnusedAll(t *testing.T) {
	clientset := createTestAllClientset(t)
	apiExtClient, dynamicClient := testutils.CreateTestCRDs(t)

	opts := common.Opts{GroupBy: "namespace"}
	output, err := GetUnusedAll(&filters.Options{}, clientset, apiExtClient, dynamicClient, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedAll: %v", err)
	}

	var actual map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actual); err != nil {
		t.Fatalf("Error unmarshaling output: %v", err)
	}

	if !core.Contains(actual[testutils.TestNamespace]["ConfigMap"], "configmap-1") {
		t.Errorf("Expected configmap-1 in output, got %v", actual)
	}
	if !core.Contains(actual[""]["ClusterRole"], "test-cluster-role") {
		t.Errorf("Expected test-cluster-role in output, got %v", actual)
	}
	if !core.Contains(actual[""]["Node"], "test-node") {
		t.Errorf("Expected test-node in output, got %v", actual)
	}
}

func TestGetUnusedAllTable(t *testing.T) {
	clientset := createTestAllClientset(t)
	apiExtClient, dynamicClient := testutils.CreateTestCRDs(t)

	opts := common.Opts{GroupBy: "namespace"}
	output, err := GetUnusedAll(&filters.Options{}, clientset, apiExtClient, dynamicClient, "table", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedAll: %v", err)
	}

	for _, expected := range []string{"configmap-1", "test-pv", "test-cluster-role"} {
		if !strings.Contains(output, expected) {
			t.Errorf("Expected output to contain %q, got %s", expected, output)
		}
	}
}

func TestGetUnusedAllWithIncludeNamespaces(t *testing.T) {
	clientset := createTestAllClientset(t)
	apiExtClient, dynamicClient := testutils.CreateTestCRDs(t)

	filterOpts := &filters.Options{
		IncludeNamespaces: []string{testutils.TestNamespace},
	}
	opts := common.Opts{GroupBy: "namespace"}
	output, err := GetUnusedAll(filterOpts, clientset, apiExtClient, dynamicClient, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedAll: %v", err)
	}

	var actual map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actual); err != nil {
		t.Fatalf("Error unmarshaling output: %v", err)
	}

	if !core.Contains(actual[testutils.TestNamespace]["ConfigMap"], "configmap-1") {
		t.Errorf("Expected configmap-1 in output, got %v", actual)
	}
	if _, exists := actual[""]; exists {
		t.Errorf("Expected no non-namespaced resources, got %v", actual)
	}
}

func TestGetUnusedAllFlags(t *testing.T) {
	SetNamespacedFlagState(true)
	t.Cleanup(func() { SetNamespacedFlagState(false) })

	clientset := createTestAllClientset(t)
	apiExtClient, dynamicClient := testutils.CreateTestCRDs(t)

	opts := common.Opts{GroupBy: "namespace", Namespaced: true}
	output, err := GetUnusedAll(&filters.Options{}, clientset, apiExtClient, dynamicClient, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedAll: %v", err)
	}

	var actual map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actual); err != nil {
		t.Fatalf("Error unmarshaling output: %v", err)
	}
	if _, exists := actual[""]; exists {
		t.Errorf("Expected namespaced-only output when Namespaced flag set, got %v", actual)
	}

	opts.Namespaced = false
	output, err = GetUnusedAll(&filters.Options{}, clientset, apiExtClient, dynamicClient, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedAll: %v", err)
	}
	actual = nil
	if err := json.Unmarshal([]byte(output), &actual); err != nil {
		t.Fatalf("Error unmarshaling output: %v", err)
	}
	if _, exists := actual[testutils.TestNamespace]; exists {
		t.Errorf("Expected non-namespaced-only output when Namespaced flag unset, got %v", actual)
	}
}

func TestSetNamespacedFlagState(t *testing.T) {
	SetNamespacedFlagState(true)
	if !NamespacedFlagUsed {
		t.Errorf("Expected NamespacedFlagUsed to be true")
	}
	SetNamespacedFlagState(false)
	if NamespacedFlagUsed {
		t.Errorf("Expected NamespacedFlagUsed to be false")
	}
}

func TestGetUnusedAllNamespacedReportsPendingDeletionOnce(t *testing.T) {
	clientset := createLonelyTestNamespace(t)

	configMap := testutils.CreateTestConfigmap(testutils.TestNamespace, "stuck-configmap", testutils.AppLabels)
	configMap.Finalizers = []string{"example.com/finalizer"}
	configMap.DeletionTimestamp = &metav1.Time{Time: time.Now()}
	if _, err := clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Create(context.TODO(), configMap, metav1.CreateOptions{}); err != nil {
		t.Fatalf("Error creating fake ConfigMap: %v", err)
	}

	service := testutils.CreateTestPendingDeletionService("stuck-service", map[string]string{})
	if _, err := clientset.CoreV1().Services(testutils.TestNamespace).Create(context.TODO(), service, metav1.CreateOptions{}); err != nil {
		t.Fatalf("Error creating fake Service: %v", err)
	}
	testutils.CreateTestServiceEndpoints(t, clientset, "stuck-service", 0)

	output, err := GetUnusedAllNamespaced(&filters.Options{}, clientset, testutils.CreateTestServiceMonitorClient(), "json", common.Opts{GroupBy: "namespace", ShowReason: true})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	var actual map[string]map[string][]core.ResourceInfo
	if err := json.Unmarshal([]byte(output), &actual); err != nil {
		t.Fatalf("Error unmarshaling output: %v", err)
	}

	for resourceType, name := range map[string]string{"ConfigMap": "stuck-configmap", "Service": "stuck-service"} {
		expected := []core.ResourceInfo{{Name: name, Reason: core.PendingDeletionReason}}
		if !slices.Equal(actual[testutils.TestNamespace][resourceType], expected) {
			t.Errorf("Expected %s results %v, got %v", resourceType, expected, actual[testutils.TestNamespace][resourceType])
		}
	}
	if got := strings.Count(output, "stuck-"); got != 2 {
		t.Errorf("Expected each stuck resource exactly once in the output, got %d matches:\n%s", got, output)
	}
}

func TestGetUnusedAllNamespacedListsPersistentVolumesOnce(t *testing.T) {
	clientset := fake.NewClientset()
	for _, ns := range []string{"ns-a", "ns-b", "ns-c"} {
		if _, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
			ObjectMeta: metav1.ObjectMeta{Name: ns},
		}, metav1.CreateOptions{}); err != nil {
			t.Fatalf("Error creating namespace %s: %v", ns, err)
		}
		if _, err := clientset.CoreV1().Secrets(ns).Create(context.TODO(), testutils.CreateTestSecret(ns, "orphan", testutils.AppLabels), metav1.CreateOptions{}); err != nil {
			t.Fatalf("Error creating fake secret: %v", err)
		}
	}
	clientset.ClearActions()

	opts := common.Opts{NoInteractive: true, GroupBy: "namespace"}
	if _, err := GetUnusedAllNamespaced(&filters.Options{}, clientset, testutils.CreateTestServiceMonitorClient(), "json", opts); err != nil {
		t.Fatalf("Error calling GetUnusedAllNamespaced: %v", err)
	}
	count := 0
	for _, action := range clientset.Actions() {
		if action.Matches("list", "persistentvolumes") {
			count++
		}
	}
	if count != 1 {
		t.Errorf("Expected PersistentVolumes to be listed once for 3 namespaces, got %d", count)
	}
}
