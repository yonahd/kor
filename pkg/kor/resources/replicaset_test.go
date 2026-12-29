package resources

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/kubernetes/scheme"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/testutils"
)

func createTestReplicaSets(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testutils.TestNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testutils.TestNamespace, err)
	}

	var count1 int32 = 1
	replicaSet1 := testutils.CreateTestReplicaSet(testutils.TestNamespace, "test-replicaSet1", &count1, &appsv1.ReplicaSetStatus{
		Replicas:             count1,
		AvailableReplicas:    count1,
		ReadyReplicas:        count1,
		FullyLabeledReplicas: count1,
	})
	var count2 int32 = 0
	replicaSet2 := testutils.CreateTestReplicaSet(testutils.TestNamespace, "test-replicaSet2", &count2, &appsv1.ReplicaSetStatus{
		Replicas:             count2,
		AvailableReplicas:    count2,
		ReadyReplicas:        count2,
		FullyLabeledReplicas: count2,
	})

	_, err = clientset.AppsV1().ReplicaSets(testutils.TestNamespace).Create(context.TODO(), replicaSet1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake replicaSet: %v", err)
	}

	_, err = clientset.AppsV1().ReplicaSets(testutils.TestNamespace).Create(context.TODO(), replicaSet2, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake replicaSet: %v", err)
	}
	return clientset
}

func TestProcessNamespaceReplicaSets(t *testing.T) {
	clientset := createTestReplicaSets(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedReplicaSets(&filters.Options{}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedReplicaSetsStructured: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		testutils.TestNamespace: {
			"ReplicaSet": {"test-replicaSet2"},
		},
	}

	var actualOutput map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actualOutput); err != nil {
		t.Fatalf("Error unmarshaling actual output: %v", err)
	}

	if !reflect.DeepEqual(expectedOutput, actualOutput) {
		t.Errorf("Expected output does not match actual output: %v", actualOutput)
	}
}

func TestFilterDeploymentOwnedReplicaSets(t *testing.T) {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testutils.TestNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testutils.TestNamespace, err)
	}

	// Create a deployment
	deployment := testutils.CreateTestDeployment(testutils.TestNamespace, "test-deployment", 1, testutils.AppLabels)
	_, err = clientset.AppsV1().Deployments(testutils.TestNamespace).Create(context.TODO(), deployment, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake deployment: %v", err)
	}

	// Create two replicasets - one owned by deployment, one standalone
	var count int32 = 0

	// ReplicaSet owned by deployment
	ownedRS := testutils.CreateTestReplicaSet(testutils.TestNamespace, "owned-rs", &count, &appsv1.ReplicaSetStatus{
		Replicas:             count,
		AvailableReplicas:    count,
		ReadyReplicas:        count,
		FullyLabeledReplicas: count,
	})
	// Add owner reference to deployment
	ownedRS.OwnerReferences = []v1.OwnerReference{
		{
			Kind: "Deployment",
			Name: "test-deployment",
		},
	}

	// Standalone ReplicaSet
	standaloneRS := testutils.CreateTestReplicaSet(testutils.TestNamespace, "standalone-rs", &count, &appsv1.ReplicaSetStatus{
		Replicas:             count,
		AvailableReplicas:    count,
		ReadyReplicas:        count,
		FullyLabeledReplicas: count,
	})

	_, err = clientset.AppsV1().ReplicaSets(testutils.TestNamespace).Create(context.TODO(), ownedRS, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake replicaSet: %v", err)
	}

	_, err = clientset.AppsV1().ReplicaSets(testutils.TestNamespace).Create(context.TODO(), standaloneRS, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake replicaSet: %v", err)
	}

	// Test without filter - should return both
	filterOptsNoSkip := &filters.Options{IgnoreOwnerReferences: false}
	unusedWithoutFilter, err := processNamespaceReplicaSets(clientset, testutils.TestNamespace, filterOptsNoSkip, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused replica sets: %v", err)
	}

	if len(unusedWithoutFilter) != 2 {
		t.Errorf("Expected 2 unused ReplicaSet objects without filter, got %d", len(unusedWithoutFilter))
	}

	// Test with filter - should return only standalone
	filterOptsWithSkip := &filters.Options{IgnoreOwnerReferences: true}
	unusedWithFilter, err := processNamespaceReplicaSets(clientset, testutils.TestNamespace, filterOptsWithSkip, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused replica sets: %v", err)
	}

	if len(unusedWithFilter) != 1 {
		t.Errorf("Expected 1 unused ReplicaSet object with filter, got %d", len(unusedWithFilter))
	}

	if unusedWithFilter[0].Name != "standalone-rs" {
		t.Errorf("Expected standalone-rs to be unused, got %s", unusedWithFilter[0].Name)
	}
}

func init() {
	scheme.Scheme = runtime.NewScheme()
	_ = appsv1.AddToScheme(scheme.Scheme)
}
