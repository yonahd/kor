package kor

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
)

func createTestStatefulSets(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testNamespace, err)
	}

	sts1 := CreateTestStatefulSet(testNamespace, "test-sts1", 0, AppLabels)
	_, err = clientset.AppsV1().StatefulSets(testNamespace).Create(context.TODO(), sts1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "StatefulSet", err)
	}

	sts2 := CreateTestStatefulSet(testNamespace, "test-sts2", 1, AppLabels)
	_, err = clientset.AppsV1().StatefulSets(testNamespace).Create(context.TODO(), sts2, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "StatefulSet", err)
	}

	sts3 := CreateTestStatefulSet(testNamespace, "test-sts3", 1, UsedLabels)
	_, err = clientset.AppsV1().StatefulSets(testNamespace).Create(context.TODO(), sts3, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "StatefulSet", err)
	}

	sts4 := CreateTestStatefulSet(testNamespace, "test-sts4", 1, UnusedLabels)
	_, err = clientset.AppsV1().StatefulSets(testNamespace).Create(context.TODO(), sts4, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "StatefulSet", err)
	}

	return clientset
}

func TestProcessNamespaceStatefulSets(t *testing.T) {
	clientset := createTestStatefulSets(t)

	statefulSetsWithoutReplicas, err := processNamespaceStatefulSets(clientset, testNamespace, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	if len(statefulSetsWithoutReplicas) != 2 {
		t.Errorf("Expected 2 Deployment without replicas, got %d", len(statefulSetsWithoutReplicas))
	}

	if statefulSetsWithoutReplicas[0].Name != "test-sts1" || statefulSetsWithoutReplicas[1].Name != "test-sts4" {
		t.Errorf("Expected 'test-sts1' and 'test-sts4, got %s, %s", statefulSetsWithoutReplicas[0], statefulSetsWithoutReplicas[1])
	}
}

func TestProcessNamespaceStatefulSetExceptions(t *testing.T) {
	const namespace = "gmp-system"
	const excepted = "alertmanager"
	const unused = "unused-statefulset"
	clientset := fake.NewClientset(
		CreateTestStatefulSet(namespace, excepted, 0, AppLabels),
		CreateTestStatefulSet(namespace, unused, 0, AppLabels),
	)

	for _, tc := range []struct {
		deleteFlag bool
		want       string
	}{
		{false, unused},
		{true, unused + "-DELETED"},
	} {
		opts := common.Opts{DeleteFlag: tc.deleteFlag, NoInteractive: true}
		got, err := processNamespaceStatefulSets(clientset, namespace, &filters.Options{}, opts)
		if err != nil {
			t.Fatalf("Error retrieving unused StatefulSets: %v", err)
		}
		if len(got) != 1 || got[0].Name != tc.want {
			t.Errorf("Expected only %q, got %v", tc.want, got)
		}
	}
	if _, err := clientset.AppsV1().StatefulSets(namespace).Get(t.Context(), excepted, v1.GetOptions{}); err != nil {
		t.Errorf("Expected StatefulSet %q to remain: %v", excepted, err)
	}
}

func TestGetUnusedStatefulSetsStructured(t *testing.T) {
	clientset := createTestStatefulSets(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedStatefulSets(&filters.Options{}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedStatefulSetsStructured: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		testNamespace: {
			"StatefulSet": {
				"test-sts1",
				"test-sts4",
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
