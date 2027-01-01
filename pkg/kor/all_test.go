package kor

import (
	"context"
	"encoding/json"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

func createTestNonNamespacedResources(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset(createTestReadyNode("test-node"))

	pv := CreateTestPV("test-pv", "Available", AppLabels, "test-sc1")
	_, err := clientset.CoreV1().PersistentVolumes().Create(context.TODO(), pv, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake PV: %v", err)
	}

	clusterRole := CreateTestClusterRole("test-cluster-role", AppLabels)
	_, err = clientset.RbacV1().ClusterRoles().Create(context.TODO(), clusterRole, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ClusterRole: %v", err)
	}

	storageClass := CreateTestStorageClass("test-sc", "kor.com")
	_, err = clientset.StorageV1().StorageClasses().Create(context.TODO(), storageClass, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake StorageClass: %v", err)
	}

	priorityClass := CreateTestPriorityClass("test-pc", 1000)
	_, err = clientset.SchedulingV1().PriorityClasses().Create(context.TODO(), priorityClass, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake PriorityClass: %v", err)
	}

	return clientset
}

func createLonelyTestNamespace(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{Name: testNamespace},
	}, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testNamespace, err)
	}

	return clientset
}

func TestGetUnusedAllNamespacedGroupByNamespace(t *testing.T) {
	clientset := createTestMultiResources(t)

	opts := common.Opts{GroupBy: "namespace"}
	output, err := GetUnusedAllNamespaced(&filters.Options{}, clientset, nil, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedAllNamespaced: %v", err)
	}

	var actual map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actual); err != nil {
		t.Fatalf("Error unmarshaling output: %v", err)
	}

	configMaps := actual[testNamespace]["ConfigMap"]
	if !contains(configMaps, "configmap-1") {
		t.Errorf("Expected configmap-1 in output, got %v", configMaps)
	}
	deployments := actual[testNamespace]["Deployment"]
	if !contains(deployments, "test-deployment1") {
		t.Errorf("Expected test-deployment1 in output, got %v", deployments)
	}
}

func TestGetUnusedAllNamespacedGroupByResource(t *testing.T) {
	clientset := createTestMultiResources(t)

	opts := common.Opts{GroupBy: "resource"}
	output, err := GetUnusedAllNamespaced(&filters.Options{}, clientset, nil, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedAllNamespaced: %v", err)
	}

	var actual map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actual); err != nil {
		t.Fatalf("Error unmarshaling output: %v", err)
	}

	namespaces := actual["ConfigMap"]
	if !contains(namespaces[testNamespace], "configmap-1") {
		t.Errorf("Expected configmap-1 in output, got %v", namespaces)
	}
}

func TestGetUnusedAllNamespacedTable(t *testing.T) {
	clientset := createTestMultiResources(t)

	opts := common.Opts{GroupBy: "namespace"}
	output, err := GetUnusedAllNamespaced(&filters.Options{}, clientset, nil, "table", opts)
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
	output, err := GetUnusedAllNamespaced(&filters.Options{}, clientset, nil, "table", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedAllNamespaced: %v", err)
	}

	for _, expected := range []string{"Unused ConfigMaps", "configmap-1"} {
		if !strings.Contains(output, expected) {
			t.Errorf("Expected output to contain %q, got %s", expected, output)
		}
	}
}

func TestGetUnusedAllNamespacedYAML(t *testing.T) {
	clientset := createTestMultiResources(t)

	opts := common.Opts{GroupBy: "namespace"}
	output, err := GetUnusedAllNamespaced(&filters.Options{}, clientset, nil, "yaml", opts)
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
	output, err := GetUnusedAllNamespaced(&filters.Options{}, clientset, nil, "table", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedAllNamespaced: %v", err)
	}

	if !strings.Contains(output, "No unused resources found in the namespace") {
		t.Errorf("Expected verbose empty message, got %s", output)
	}
}

func TestGetUnusedAllNonNamespaced(t *testing.T) {
	clientset := createTestNonNamespacedResources(t)
	apiExtClient, dynamicClient := createTestCRDs(t)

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
	if !contains(nonNamespaced["Pv"], "test-pv") {
		t.Errorf("Expected test-pv in output, got %v", nonNamespaced["Pv"])
	}
	if !contains(nonNamespaced["ClusterRole"], "test-cluster-role") {
		t.Errorf("Expected test-cluster-role in output, got %v", nonNamespaced["ClusterRole"])
	}
	if !contains(nonNamespaced["StorageClass"], "test-sc") {
		t.Errorf("Expected test-sc in output, got %v", nonNamespaced["StorageClass"])
	}
	if !contains(nonNamespaced["PriorityClass"], "test-pc") {
		t.Errorf("Expected test-pc in output, got %v", nonNamespaced["PriorityClass"])
	}
	if len(nonNamespaced["Crd"]) != 2 {
		t.Errorf("Expected 2 unused CRDs, got %v", nonNamespaced["Crd"])
	}
}

func TestGetUnusedAllNamespacedDeletesAfterScan(t *testing.T) {
	// With one worker the collectors run in order, StatefulSets before PVCs.
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))

	clientset := fake.NewClientset(
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: testNamespace}},
		createTestStatefulSetWithClaims(testNamespace, "db", 0, "data"),
		CreateTestPVC(testNamespace, "data-db-0", AppLabels, ""),
		CreateTestPVC(testNamespace, "unused-pvc", AppLabels, ""),
	)

	opts := common.Opts{GroupBy: "namespace", ShowReason: true, DeleteFlag: true, NoInteractive: true}
	output, err := GetUnusedAllNamespaced(&filters.Options{}, clientset, nil, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedAllNamespaced: %v", err)
	}

	var actual map[string]map[string][]ResourceInfo
	if err := json.Unmarshal([]byte(output), &actual); err != nil {
		t.Fatalf("Error unmarshaling output: %v", err)
	}
	for resourceType, expected := range map[string][]ResourceInfo{
		"Deployment":  {},
		"StatefulSet": {{Name: "db-DELETED", Reason: "StatefulSet has no replicas"}},
		"Pvc":         {{Name: "unused-pvc-DELETED", Reason: "PVC is not in use"}},
	} {
		if !reflect.DeepEqual(actual[testNamespace][resourceType], expected) {
			t.Errorf("Expected %s results %v, got %v", resourceType, expected, actual[testNamespace][resourceType])
		}
	}

	if _, err := clientset.CoreV1().PersistentVolumeClaims(testNamespace).Get(context.TODO(), "data-db-0", metav1.GetOptions{}); err != nil {
		t.Errorf("Expected data-db-0 to remain, got %v", err)
	}
	if _, err := clientset.CoreV1().PersistentVolumeClaims(testNamespace).Get(context.TODO(), "unused-pvc", metav1.GetOptions{}); !errors.IsNotFound(err) {
		t.Errorf("Expected unused-pvc to be deleted, got %v", err)
	}
	if _, err := clientset.AppsV1().StatefulSets(testNamespace).Get(context.TODO(), "db", metav1.GetOptions{}); !errors.IsNotFound(err) {
		t.Errorf("Expected db to be deleted, got %v", err)
	}
}

func TestGetUnusedAllNonNamespacedDelete(t *testing.T) {
	clientset := createTestNonNamespacedResources(t)
	apiExtClient, dynamicClient := createTestCRDs(t)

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
		if !contains(nonNamespaced[resourceType], name+"-DELETED") {
			t.Errorf("Expected %s-DELETED in %s output, got %v", name, resourceType, nonNamespaced[resourceType])
		}
	}
	if !contains(nonNamespaced["Node"], "test-node") {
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
	apiExtClient, dynamicClient := createTestCRDs(t)

	opts := common.Opts{GroupBy: "resource"}
	output, err := GetUnusedAllNonNamespaced(&filters.Options{}, clientset, apiExtClient, dynamicClient, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedAllNonNamespaced: %v", err)
	}

	var actual map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actual); err != nil {
		t.Fatalf("Error unmarshaling output: %v", err)
	}

	if !contains(actual["Pv"][""], "test-pv") {
		t.Errorf("Expected test-pv in output, got %v", actual["Pv"])
	}
	if !contains(actual["ClusterRole"][""], "test-cluster-role") {
		t.Errorf("Expected test-cluster-role in output, got %v", actual["ClusterRole"])
	}
}

func createTestAllClientset(t *testing.T) *fake.Clientset {
	clientset := createTestMultiResources(t)

	if _, err := clientset.CoreV1().Nodes().Create(context.TODO(), createTestReadyNode("test-node"), metav1.CreateOptions{}); err != nil {
		t.Fatalf("Error creating fake Node: %v", err)
	}

	_, err := clientset.CoreV1().PersistentVolumes().Create(context.TODO(), CreateTestPV("test-pv", "Available", AppLabels, "test-sc1"), metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake PV: %v", err)
	}

	_, err = clientset.RbacV1().ClusterRoles().Create(context.TODO(), CreateTestClusterRole("test-cluster-role", AppLabels), metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ClusterRole: %v", err)
	}

	_, err = clientset.StorageV1().StorageClasses().Create(context.TODO(), CreateTestStorageClass("test-sc", "kor.com"), metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake StorageClass: %v", err)
	}

	_, err = clientset.SchedulingV1().PriorityClasses().Create(context.TODO(), CreateTestPriorityClass("test-pc", 1000), metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake PriorityClass: %v", err)
	}

	return clientset
}

func TestGetUnusedAll(t *testing.T) {
	clientset := createTestAllClientset(t)
	apiExtClient, dynamicClient := createTestCRDs(t)

	opts := common.Opts{GroupBy: "namespace"}
	output, err := GetUnusedAll(&filters.Options{}, clientset, apiExtClient, dynamicClient, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedAll: %v", err)
	}

	var actual map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actual); err != nil {
		t.Fatalf("Error unmarshaling output: %v", err)
	}

	if !contains(actual[testNamespace]["ConfigMap"], "configmap-1") {
		t.Errorf("Expected configmap-1 in output, got %v", actual)
	}
	if !contains(actual[""]["ClusterRole"], "test-cluster-role") {
		t.Errorf("Expected test-cluster-role in output, got %v", actual)
	}
	if !contains(actual[""]["Node"], "test-node") {
		t.Errorf("Expected test-node in output, got %v", actual)
	}
}

func TestGetUnusedAllTable(t *testing.T) {
	clientset := createTestAllClientset(t)
	apiExtClient, dynamicClient := createTestCRDs(t)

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
	apiExtClient, dynamicClient := createTestCRDs(t)

	filterOpts := &filters.Options{
		IncludeNamespaces: []string{testNamespace},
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

	if !contains(actual[testNamespace]["ConfigMap"], "configmap-1") {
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
	apiExtClient, dynamicClient := createTestCRDs(t)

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
	if _, exists := actual[testNamespace]; exists {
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

	configMap := CreateTestConfigMap(testNamespace, "stuck-configmap", AppLabels)
	configMap.Finalizers = []string{"example.com/finalizer"}
	configMap.DeletionTimestamp = &metav1.Time{Time: time.Now()}
	if _, err := clientset.CoreV1().ConfigMaps(testNamespace).Create(context.TODO(), configMap, metav1.CreateOptions{}); err != nil {
		t.Fatalf("Error creating fake ConfigMap: %v", err)
	}

	service := createTestPendingDeletionService("stuck-service", map[string]string{})
	if _, err := clientset.CoreV1().Services(testNamespace).Create(context.TODO(), service, metav1.CreateOptions{}); err != nil {
		t.Fatalf("Error creating fake Service: %v", err)
	}
	createTestServiceEndpoints(t, clientset, "stuck-service", 0)

	output, err := GetUnusedAllNamespaced(&filters.Options{}, clientset, nil, "json", common.Opts{GroupBy: "namespace", ShowReason: true})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	var actual map[string]map[string][]ResourceInfo
	if err := json.Unmarshal([]byte(output), &actual); err != nil {
		t.Fatalf("Error unmarshaling output: %v", err)
	}

	for resourceType, name := range map[string]string{"ConfigMap": "stuck-configmap", "Service": "stuck-service"} {
		expected := []ResourceInfo{{Name: name, Reason: pendingDeletionReason}}
		if !slices.Equal(actual[testNamespace][resourceType], expected) {
			t.Errorf("Expected %s results %v, got %v", resourceType, expected, actual[testNamespace][resourceType])
		}
	}
	if got := strings.Count(output, "stuck-"); got != 2 {
		t.Errorf("Expected each stuck resource exactly once in the output, got %d matches:\n%s", got, output)
	}
}
