package kor

import (
	"context"
	"encoding/json"
	"reflect"
	"runtime"
	"slices"
	"sort"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kor/resources"
	"github.com/yonahd/kor/pkg/testutils"
)

func createTestMultiResources(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	core.ResourceKindList = map[string]core.ResourceKind{
		"configmap": {
			Plural:     "configmaps",
			ShortNames: []string{"cm"},
		},
		"poddisruptionbudget": {
			Plural:     "poddisruptionbudgets",
			ShortNames: []string{"pdb"},
		},
		"deployment": {
			Plural:     "deployments",
			ShortNames: []string{"deploy"},
		},
	}

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testutils.TestNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testutils.TestNamespace, err)
	}

	deployment1 := testutils.CreateTestDeployment(testutils.TestNamespace, "test-deployment1", 0, testutils.AppLabels)
	_, err = clientset.AppsV1().Deployments(testutils.TestNamespace).Create(context.TODO(), deployment1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake deployment: %v", err)
	}

	configmap1 := testutils.CreateTestConfigmap(testutils.TestNamespace, "configmap-1", testutils.AppLabels)
	_, err = clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Create(context.TODO(), configmap1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake configmap: %v", err)
	}

	return clientset

}

func TestRetrieveNamespaceDiff(t *testing.T) {
	clientset := createTestMultiResources(t)
	resourceList := []string{"cm", "pdb", "deployment"}
	filterOpts := &filters.Options{}

	namespaceDiff := retrieveNamespaceDiffs(resources.NamespacedCollectors(clientset, testutils.CreateTestServiceMonitorClient(), filterOpts, common.Opts{}), testutils.TestNamespace, resourceList)

	if len(namespaceDiff) != 3 {
		t.Fatalf("Expected 3 diffs, got %d", len(namespaceDiff))
	}

	if namespaceDiff[0].ResourceType != "ConfigMap" && namespaceDiff[0].Diff[0].Name != "configmap-1" {
		t.Fatalf("Expected configmap-1, got %s", namespaceDiff[0].Diff[0].Name)
	}

	if namespaceDiff[1].ResourceType != "Pdb" && namespaceDiff[1].Diff != nil {
		t.Fatalf("Expected nil, got %s", namespaceDiff[1].Diff[0].Name)
	}

	if namespaceDiff[2].ResourceType != "Deployment" && namespaceDiff[2].Diff[0].Name != "test-deployment1" {
		t.Fatalf("Expected test-deployment1, got %s", namespaceDiff[2].Diff[0].Name)
	}

}

func TestGetUnusedMulti(t *testing.T) {
	clientset := createTestMultiResources(t)
	resourceList := "cm,pdb,deployment"

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedMulti(resourceList, &filters.Options{}, clientset, nil, testutils.CreateTestServiceMonitorClient(), "json", opts)

	if err != nil {
		t.Fatalf("Error calling GetUnusedMulti: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		"test-namespace": {
			"ConfigMap": {
				"configmap-1",
			},
			"Deployment": {
				"test-deployment1",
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

func TestGetUnusedMultiGroupByResource(t *testing.T) {
	clientset := createTestMultiResources(t)
	resourceList := "cm,pdb,deployment"

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "resource",
	}

	output, err := GetUnusedMulti(resourceList, &filters.Options{}, clientset, nil, testutils.CreateTestServiceMonitorClient(), "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedMulti: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		"ConfigMap": {
			"test-namespace": {
				"configmap-1",
			},
		},
		"Deployment": {
			"test-namespace": {
				"test-deployment1",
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

func TestGetUnusedMultiWithMultipleResources(t *testing.T) {
	clientset := fake.NewClientset()

	core.ResourceKindList = map[string]core.ResourceKind{
		"configmap": {
			Plural:     "configmaps",
			ShortNames: []string{"cm"},
		},
		"secret": {
			Plural:     "secrets",
			ShortNames: []string{},
		},
		"deployment": {
			Plural:     "deployments",
			ShortNames: []string{"deploy"},
		},
	}

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testutils.TestNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testutils.TestNamespace, err)
	}

	// Create multiple test resources
	deployment1 := testutils.CreateTestDeployment(testutils.TestNamespace, "test-deployment1", 0, testutils.AppLabels)
	_, err = clientset.AppsV1().Deployments(testutils.TestNamespace).Create(context.TODO(), deployment1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake deployment: %v", err)
	}

	configmap1 := testutils.CreateTestConfigmap(testutils.TestNamespace, "configmap-1", testutils.AppLabels)
	_, err = clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Create(context.TODO(), configmap1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake configmap: %v", err)
	}

	secret1 := testutils.CreateTestSecret(testutils.TestNamespace, "secret-1", testutils.AppLabels)
	_, err = clientset.CoreV1().Secrets(testutils.TestNamespace).Create(context.TODO(), secret1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake secret: %v", err)
	}

	resourceList := "configmap,secret,deployment"

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedMulti(resourceList, &filters.Options{}, clientset, nil, testutils.CreateTestServiceMonitorClient(), "json", opts)

	if err != nil {
		t.Fatalf("Error calling GetUnusedMulti: %v", err)
	}

	var actualOutput map[string]map[string][]interface{}
	if err := json.Unmarshal([]byte(output), &actualOutput); err != nil {
		t.Fatalf("Error unmarshaling actual output: %v", err)
	}

	// Verify all three resource types are present in output
	if _, exists := actualOutput[testutils.TestNamespace]["ConfigMap"]; !exists {
		t.Errorf("ConfigMap should be present in output")
	}
	if _, exists := actualOutput[testutils.TestNamespace]["Secret"]; !exists {
		t.Errorf("Secret should be present in output")
	}
	if _, exists := actualOutput[testutils.TestNamespace]["Deployment"]; !exists {
		t.Errorf("Deployment should be present in output")
	}

	t.Logf("Multi-resource output: %s", output)
}

func TestGetCanonicalResourceType(t *testing.T) {
	_ = createTestMultiResources(t)

	cases := []struct {
		input    string
		expected string
	}{
		{"configmap", "configmap"},
		{"ConfigMap", "configmap"},
		{"configmaps", "configmap"},
		{"cm", "configmap"},
		{"poddisruptionbudgets", "poddisruptionbudget"},
		{"pdb", "poddisruptionbudget"},
		{"deploy", "deployment"},
		{"unknown", "unknown"},
	}

	for _, c := range cases {
		got := getCanonicalResourceType(c.input)
		if got != c.expected {
			t.Errorf("For input %q expected %q, got %q", c.input, c.expected, got)
		}
	}
}

func TestRetrieveNoNamespaceDiff(t *testing.T) {
	clientset := fake.NewClientset()

	core.ResourceKindList = map[string]core.ResourceKind{
		"configmap": {
			Plural:     "configmaps",
			ShortNames: []string{"cm"},
		},
		"persistentvolume": {
			Plural:     "persistentvolumes",
			ShortNames: []string{"pv"},
		},
		"clusterrole": {
			Plural:     "clusterroles",
			ShortNames: []string{},
		},
		"customresourcedefinition": {
			Plural:     "customresourcedefinitions",
			ShortNames: []string{"crd"},
		},
	}

	_, err := clientset.CoreV1().PersistentVolumes().Create(context.TODO(), testutils.CreateTestPv("test-pv", "Available", testutils.AppLabels, "test-sc1"), v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake PV: %v", err)
	}

	_, err = clientset.RbacV1().ClusterRoles().Create(context.TODO(), testutils.CreateTestClusterRole("test-cluster-role", testutils.AppLabels), v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ClusterRole: %v", err)
	}

	apiExtClient, dynamicClient := testutils.CreateTestCRDs(t)

	noNamespaceDiff, clearedResourceList := retrieveNoNamespaceDiff(
		clientset,
		apiExtClient,
		dynamicClient,
		[]string{"configmap", "persistentvolume", "clusterrole", "customresourcedefinition"},
		&filters.Options{},
		common.Opts{GroupBy: "namespace"},
	)

	if len(clearedResourceList) != 1 || clearedResourceList[0] != "configmap" {
		t.Errorf("Expected only configmap to remain, got %v", clearedResourceList)
	}

	if len(noNamespaceDiff) != 3 {
		t.Fatalf("Expected 3 non-namespaced diffs, got %d", len(noNamespaceDiff))
	}

	var resourceTypes []string
	for _, diff := range noNamespaceDiff {
		resourceTypes = append(resourceTypes, diff.ResourceType)
		if len(diff.Diff) == 0 {
			t.Errorf("Expected non-empty diff for %s", diff.ResourceType)
		}
	}

	for _, expected := range []string{"Pv", "ClusterRole", "Crd"} {
		if !core.Contains(resourceTypes, expected) {
			t.Errorf("Expected diff of type %s, got %v", expected, resourceTypes)
		}
	}
}

func TestGetUnusedMultiWithNonNamespacedResources(t *testing.T) {
	clientset := fake.NewClientset(testutils.CreateTestReadyNode("test-node"))

	core.ResourceKindList = map[string]core.ResourceKind{
		"configmap": {
			Plural:     "configmaps",
			ShortNames: []string{"cm"},
		},
		"persistentvolume": {
			Plural:     "persistentvolumes",
			ShortNames: []string{"pv"},
		},
		"priorityclass": {
			Plural:     "priorityclasses",
			ShortNames: []string{},
		},
		"node":  {Plural: "nodes"},
		"nodes": {Plural: "nodes"}, // metrics.k8s.io, no singular name
	}

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testutils.TestNamespace},
	}, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testutils.TestNamespace, err)
	}

	_, err = clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Create(context.TODO(), testutils.CreateTestConfigmap(testutils.TestNamespace, "configmap-1", testutils.AppLabels), v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake configmap: %v", err)
	}

	_, err = clientset.CoreV1().PersistentVolumes().Create(context.TODO(), testutils.CreateTestPv("test-pv", "Available", testutils.AppLabels, "test-sc1"), v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake PV: %v", err)
	}

	_, err = clientset.SchedulingV1().PriorityClasses().Create(context.TODO(), testutils.CreateTestPriorityClass("test-pc", 1000), v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake PriorityClass: %v", err)
	}

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedMulti("configmap,persistentvolume,priorityclass,nodes", &filters.Options{}, clientset, nil, testutils.CreateTestServiceMonitorClient(), "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedMulti: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		testutils.TestNamespace: {
			"ConfigMap": {
				"configmap-1",
			},
		},
		"": {
			"Pv": {
				"test-pv",
			},
			"PriorityClass": {
				"test-pc",
			},
			"Node": {"test-node"},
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

func TestRetrieveResourceDiffsImprovesSpeedWithParallelism(t *testing.T) {
	resourceList := []string{"configmap", "deployment", "secret", "pod"}
	originalMaxProcs := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(originalMaxProcs)

	diffRetriever := func(resource string) core.ResourceDiff {
		time.Sleep(40 * time.Millisecond)
		return core.ResourceDiff{ResourceType: resource}
	}

	start := time.Now()
	sequentialDiffs := retrieveResourceDiffs(resourceList, diffRetriever)
	sequentialDuration := time.Since(start)

	runtime.GOMAXPROCS(4)
	start = time.Now()
	parallelDiffs := retrieveResourceDiffs(resourceList, diffRetriever)
	parallelDuration := time.Since(start)

	if !reflect.DeepEqual(sequentialDiffs, parallelDiffs) {
		t.Fatalf("Expected same diff results for sequential and parallel retrieval")
	}

	t.Logf("multi helper sequential duration=%s parallel duration=%s", sequentialDuration, parallelDuration)
	if parallelDuration >= sequentialDuration {
		t.Fatalf("Expected parallel execution to be faster. sequential=%s parallel=%s", sequentialDuration, parallelDuration)
	}
}

// mutationNames returns the object names of the delete, update and patch calls
// the fake clientset recorded for a resource, in call order.
func mutationNames(clientset *fake.Clientset, resource string) []string {
	var names []string
	for _, action := range clientset.Actions() {
		if action.GetResource().Resource != resource {
			continue
		}
		switch a := action.(type) {
		case k8stesting.DeleteAction:
			names = append(names, "delete:"+a.GetName())
		case k8stesting.PatchAction:
			names = append(names, "patch:"+a.GetName())
		case k8stesting.UpdateAction:
			if obj, ok := a.GetObject().(v1.Object); ok {
				names = append(names, "update:"+obj.GetName())
			}
		}
	}
	return names
}

func TestGetUnusedMultiDeletesEachResourceOnce(t *testing.T) {
	// Kinds collected with opts (ConfigMap, ClusterRoleBinding, Pvc, Pdb, Hpa) used
	// to be deleted by their collector and again by multi, on the -DELETED names.
	// Kinds collected without opts (PV) are deleted by multi only. The result type
	// names ("Pvc", "Pdb", "Hpa", "Pv") must map to the types core.DeleteResource knows.
	for _, tc := range []struct {
		name       string
		kinds      string
		resource   string
		gvr        schema.GroupVersionResource
		namespace  string
		object     string
		setup      func(t *testing.T, clientset *fake.Clientset)
		wantDelete []string
	}{
		{
			name: "namespaced",
			gvr:  schema.GroupVersionResource{Version: "v1", Resource: "configmaps"}, namespace: testutils.TestNamespace, object: "configmap-1",
			kinds:      "cm",
			resource:   "configmaps",
			setup:      func(*testing.T, *fake.Clientset) {}, // createTestMultiResources already has configmap-1
			wantDelete: []string{"delete:configmap-1"},
		},
		{
			name: "cluster-scoped collected with opts",
			gvr:  schema.GroupVersionResource{Group: "rbac.authorization.k8s.io", Version: "v1", Resource: "clusterrolebindings"}, namespace: "", object: "test-crb",
			kinds:    "clusterrolebinding",
			resource: "clusterrolebindings",
			setup: func(t *testing.T, clientset *fake.Clientset) {
				crb := testutils.CreateTestClusterRoleBinding(testutils.TestNamespace, "test-crb", "missing-sa")
				if _, err := clientset.RbacV1().ClusterRoleBindings().Create(context.TODO(), crb, v1.CreateOptions{}); err != nil {
					t.Fatal(err)
				}
			},
			wantDelete: []string{"delete:test-crb"},
		},
		{
			name: "cluster-scoped collected without opts",
			gvr:  schema.GroupVersionResource{Version: "v1", Resource: "persistentvolumes"}, namespace: "", object: "test-pv",
			kinds:    "pv",
			resource: "persistentvolumes",
			setup: func(t *testing.T, clientset *fake.Clientset) {
				if _, err := clientset.CoreV1().PersistentVolumes().Create(context.TODO(), testutils.CreateTestPv("test-pv", "Available", testutils.AppLabels, "test-sc1"), v1.CreateOptions{}); err != nil {
					t.Fatal(err)
				}
			},
			wantDelete: []string{"delete:test-pv"},
		},
		{
			name: "pvc",
			gvr:  schema.GroupVersionResource{Version: "v1", Resource: "persistentvolumeclaims"}, namespace: testutils.TestNamespace, object: "test-pvc",
			kinds:    "pvc",
			resource: "persistentvolumeclaims",
			setup: func(t *testing.T, clientset *fake.Clientset) {
				pvc := testutils.CreateTestPvc(testutils.TestNamespace, "test-pvc", testutils.UnusedLabels, "test-sc1")
				if _, err := clientset.CoreV1().PersistentVolumeClaims(testutils.TestNamespace).Create(context.TODO(), pvc, v1.CreateOptions{}); err != nil {
					t.Fatal(err)
				}
			},
			wantDelete: []string{"delete:test-pvc"},
		},
		{
			name: "pdb",
			gvr:  schema.GroupVersionResource{Group: "policy", Version: "v1", Resource: "poddisruptionbudgets"}, namespace: testutils.TestNamespace, object: "test-pdb",
			kinds:    "pdb",
			resource: "poddisruptionbudgets",
			setup: func(t *testing.T, clientset *fake.Clientset) {
				pdb := testutils.CreateTestPdb(testutils.TestNamespace, "test-pdb", testutils.AppLabels, testutils.UnusedLabels)
				if _, err := clientset.PolicyV1().PodDisruptionBudgets(testutils.TestNamespace).Create(context.TODO(), pdb, v1.CreateOptions{}); err != nil {
					t.Fatal(err)
				}
			},
			wantDelete: []string{"delete:test-pdb"},
		},
		{
			name: "hpa",
			gvr:  schema.GroupVersionResource{Group: "autoscaling", Version: "v2", Resource: "horizontalpodautoscalers"}, namespace: testutils.TestNamespace, object: "test-hpa",
			kinds:    "hpa",
			resource: "horizontalpodautoscalers",
			setup: func(t *testing.T, clientset *fake.Clientset) {
				hpa := testutils.CreateTestHpa(testutils.TestNamespace, "test-hpa", "missing-deployment", 1, 3, testutils.UnusedLabels)
				if _, err := clientset.AutoscalingV2().HorizontalPodAutoscalers(testutils.TestNamespace).Create(context.TODO(), hpa, v1.CreateOptions{}); err != nil {
					t.Fatal(err)
				}
			},
			wantDelete: []string{"delete:test-hpa"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clientset := createTestMultiResources(t)
			core.ResourceKindList["clusterrolebinding"] = core.ResourceKind{Plural: "clusterrolebindings", ShortNames: []string{"crb"}}
			core.ResourceKindList["persistentvolume"] = core.ResourceKind{Plural: "persistentvolumes", ShortNames: []string{"pv"}}
			core.ResourceKindList["persistentvolumeclaim"] = core.ResourceKind{Plural: "persistentvolumeclaims", ShortNames: []string{"pvc"}}
			core.ResourceKindList["horizontalpodautoscaler"] = core.ResourceKind{Plural: "horizontalpodautoscalers", ShortNames: []string{"hpa"}}
			tc.setup(t, clientset)
			clientset.ClearActions()

			opts := common.Opts{DeleteFlag: true, NoInteractive: true, GroupBy: "namespace"}
			if _, err := GetUnusedMulti(tc.kinds, &filters.Options{}, clientset, nil, testutils.CreateTestServiceMonitorClient(), "json", opts); err != nil {
				t.Fatalf("Error calling GetUnusedMulti: %v", err)
			}

			if got := mutationNames(clientset, tc.resource); !reflect.DeepEqual(got, tc.wantDelete) {
				t.Errorf("Expected exactly %v, got %v", tc.wantDelete, got)
			}
			if _, err := clientset.Tracker().Get(tc.gvr, tc.namespace, tc.object); !apierrors.IsNotFound(err) {
				t.Errorf("Expected %s %s to be gone, got %v", tc.gvr.Resource, tc.object, err)
			}
		})
	}
}

func TestGetUnusedMultiNeverMutatesDisplayNames(t *testing.T) {
	// "foo" is unused and shows up as "foo-DELETED" after its deletion. A separate
	// unused object really named "foo-DELETED" must be deleted once, under its own
	// name, and nothing may be requested under the display name of the first.
	clientset := createTestMultiResources(t)
	for _, name := range []string{"foo", "foo-DELETED"} {
		if _, err := clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Create(context.TODO(), testutils.CreateTestConfigmap(testutils.TestNamespace, name, testutils.AppLabels), v1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	clientset.ClearActions()

	opts := common.Opts{DeleteFlag: true, NoInteractive: true, GroupBy: "namespace"}
	if _, err := GetUnusedMulti("cm", &filters.Options{}, clientset, nil, testutils.CreateTestServiceMonitorClient(), "json", opts); err != nil {
		t.Fatalf("Error calling GetUnusedMulti: %v", err)
	}

	got := mutationNames(clientset, "configmaps")
	sort.Strings(got)
	want := []string{"delete:configmap-1", "delete:foo", "delete:foo-DELETED"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Expected exactly %v, got %v", want, got)
	}
}

func TestDeleteResourceType(t *testing.T) {
	for result, want := range map[string]string{
		"Pv": "PV", "Pvc": "PVC", "Pdb": "PDB", "Hpa": "HPA",
		"ConfigMap": "ConfigMap", "ClusterRoleBinding": "ClusterRoleBinding",
	} {
		if got, ok := core.DeleteResourceType(context.Background(), result); !ok || got != want {
			t.Errorf("deleteResourceType(%q) = %q, %v, want %q, true", result, got, ok, want)
		}
	}
	// no delete flow
	if got, ok := core.DeleteResourceType(context.Background(), "Crd"); ok {
		t.Errorf("deleteResourceType(\"Crd\") = %q, true, want false", got)
	}
}

func TestUniqueResourceKinds(t *testing.T) {
	createTestMultiResources(t) // sets core.ResourceKindList
	got := uniqueResourceKinds([]string{"cm", "deployment", "configmaps", "ConfigMap", "deploy", "unknown", "unknown"})
	want := []string{"cm", "deployment", "unknown"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Expected %v, got %v", want, got)
	}
}

func TestGetUnusedMultiRepeatedKinds(t *testing.T) {
	// "cm,configmaps" names the same kind twice. It used to schedule two
	// collectors, so the entries were listed twice with --group-by resource and
	// were sent to the deletion twice.
	for _, tc := range []struct {
		name  string
		kinds string
	}{
		{"short name and plural", "cm,configmaps"},
		{"same name twice", "cm,cm"},
	} {
		t.Run(tc.name+"/delete", func(t *testing.T) {
			clientset := createTestMultiResources(t)
			clientset.ClearActions()
			opts := common.Opts{DeleteFlag: true, NoInteractive: true, GroupBy: "namespace"}
			if _, err := GetUnusedMulti(tc.kinds, &filters.Options{}, clientset, nil, testutils.CreateTestServiceMonitorClient(), "json", opts); err != nil {
				t.Fatalf("Error calling GetUnusedMulti: %v", err)
			}
			if got, want := mutationNames(clientset, "configmaps"), []string{"delete:configmap-1"}; !reflect.DeepEqual(got, want) {
				t.Errorf("Expected exactly %v, got %v", want, got)
			}
		})

		t.Run(tc.name+"/group by resource", func(t *testing.T) {
			clientset := createTestMultiResources(t)
			opts := common.Opts{GroupBy: "resource"}
			output, err := GetUnusedMulti(tc.kinds, &filters.Options{}, clientset, nil, testutils.CreateTestServiceMonitorClient(), "json", opts)
			if err != nil {
				t.Fatalf("Error calling GetUnusedMulti: %v", err)
			}
			var got map[string]map[string][]string
			if err := json.Unmarshal([]byte(output), &got); err != nil {
				t.Fatalf("Error unmarshaling output: %v", err)
			}
			want := map[string]map[string][]string{"ConfigMap": {testutils.TestNamespace: {"configmap-1"}}}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Expected %v, got %v", want, got)
			}
		})
	}

	t.Run("cluster-scoped delete", func(t *testing.T) {
		clientset := createTestMultiResources(t)
		core.ResourceKindList["persistentvolume"] = core.ResourceKind{Plural: "persistentvolumes", ShortNames: []string{"pv"}}
		if _, err := clientset.CoreV1().PersistentVolumes().Create(context.TODO(), testutils.CreateTestPv("test-pv", "Available", testutils.AppLabels, "test-sc1"), v1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
		clientset.ClearActions()
		opts := common.Opts{DeleteFlag: true, NoInteractive: true, GroupBy: "namespace"}
		if _, err := GetUnusedMulti("pv,persistentvolumes", &filters.Options{}, clientset, nil, testutils.CreateTestServiceMonitorClient(), "json", opts); err != nil {
			t.Fatalf("Error calling GetUnusedMulti: %v", err)
		}
		if got, want := mutationNames(clientset, "persistentvolumes"), []string{"delete:test-pv"}; !reflect.DeepEqual(got, want) {
			t.Errorf("Expected exactly %v, got %v", want, got)
		}
	})
}

func TestGetUnusedMultiDeleteLeavesCrdEntriesAsReported(t *testing.T) {
	// CRDs have no delete flow. core.DeleteResource used to drop every CRD entry from
	// the result ("not supported"), so with --delete the report lost them. They
	// are not sent to the deletion now, and the other kinds are still deleted.
	clientset := createTestMultiResources(t)
	core.ResourceKindList["persistentvolume"] = core.ResourceKind{Plural: "persistentvolumes", ShortNames: []string{"pv"}}
	core.ResourceKindList["customresourcedefinition"] = core.ResourceKind{Plural: "customresourcedefinitions", ShortNames: []string{"crd"}}
	if _, err := clientset.CoreV1().PersistentVolumes().Create(context.TODO(), testutils.CreateTestPv("test-pv", "Available", testutils.AppLabels, "test-sc1"), v1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	apiExtClient, dynamicClient := testutils.CreateTestCRDs(t)

	report := func(deleteFlag bool) map[string]map[string][]string {
		clientset.ClearActions()
		opts := common.Opts{DeleteFlag: deleteFlag, NoInteractive: true, GroupBy: "namespace"}
		output, err := GetUnusedMulti("crd,pv", &filters.Options{}, clientset, apiExtClient, dynamicClient, "json", opts)
		if err != nil {
			t.Fatalf("Error calling GetUnusedMulti: %v", err)
		}
		var got map[string]map[string][]string
		if err := json.Unmarshal([]byte(output), &got); err != nil {
			t.Fatalf("Error unmarshaling output: %v", err)
		}
		return got
	}

	withoutDelete := report(false)
	if len(withoutDelete[""]["Crd"]) == 0 {
		t.Fatalf("Expected CRD entries in the report, got %v", withoutDelete)
	}
	withDelete := report(true)
	if !reflect.DeepEqual(withDelete[""]["Crd"], withoutDelete[""]["Crd"]) {
		t.Errorf("Expected the CRD entries to be unchanged, got %v, want %v", withDelete[""]["Crd"], withoutDelete[""]["Crd"])
	}
	if got, want := mutationNames(clientset, "persistentvolumes"), []string{"delete:test-pv"}; !reflect.DeepEqual(got, want) {
		t.Errorf("Expected exactly %v, got %v", want, got)
	}
}

func TestGetUnusedMultiClearsFinalizersOnceUnderItsOwnName(t *testing.T) {
	// "foo" is unused and shows up as "foo-DELETED" after its deletion. A separate,
	// terminating object really named "foo-DELETED" is stuck on a finalizer: its
	// finalizers are cleared once, under its own name.
	clientset := createTestMultiResources(t)
	stuck := &corev1.ConfigMap{ObjectMeta: testutils.StuckMeta(testutils.TestNamespace, "foo-DELETED")}
	if _, err := clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Create(context.TODO(), stuck, v1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Create(context.TODO(), testutils.CreateTestConfigmap(testutils.TestNamespace, "foo", testutils.AppLabels), v1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	clientset.ClearActions()

	opts := common.Opts{DeleteFlag: true, NoInteractive: true, GroupBy: "namespace"}
	if _, err := GetUnusedMulti("cm", &filters.Options{}, clientset, nil, testutils.CreateTestServiceMonitorClient(), "json", opts); err != nil {
		t.Fatalf("Error calling GetUnusedMulti: %v", err)
	}

	got := mutationNames(clientset, "configmaps")
	sort.Strings(got)
	want := []string{"delete:configmap-1", "delete:foo", "update:foo-DELETED"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Expected exactly %v, got %v", want, got)
	}
}

func TestGetUnusedMultiNodeAliases(t *testing.T) {
	originalKinds := core.ResourceKindList
	t.Cleanup(func() { core.ResourceKindList = originalKinds })
	core.ResourceKindList = map[string]core.ResourceKind{
		"node":  {Plural: "nodes", ShortNames: []string{"no"}},
		"nodes": {Plural: "nodes"}, // metrics.k8s.io, no singular name
	}
	clientset := fake.NewClientset(testutils.CreateTestReadyNode("test-node"))

	output, err := GetUnusedMulti("nodes,node,no", &filters.Options{}, clientset, nil, nil, "json", common.Opts{GroupBy: "resource"})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &got); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got["Node"][""], []string{"test-node"}) {
		t.Errorf("Expected test-node once, got %s", output)
	}
	podLists := 0
	for _, action := range clientset.Actions() {
		if action.Matches("list", "pods") {
			podLists++
		}
	}
	if podLists != 1 {
		t.Errorf("Expected one pod list, got %d", podLists)
	}
}
