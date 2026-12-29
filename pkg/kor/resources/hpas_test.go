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

func createTestHpas(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testutils.TestNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testutils.TestNamespace, err)
	}

	deploymentName := "test-deployment"

	deployment1 := testutils.CreateTestDeployment(testutils.TestNamespace, deploymentName, 1, testutils.AppLabels)

	_, err = clientset.AppsV1().Deployments(testutils.TestNamespace).Create(context.TODO(), deployment1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake deployment: %v", err)
	}

	hpa1 := testutils.CreateTestHpa(testutils.TestNamespace, "test-hpa1", deploymentName, 1, 1, testutils.AppLabels)
	_, err = clientset.AutoscalingV2().HorizontalPodAutoscalers(testutils.TestNamespace).Create(context.TODO(), hpa1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake Hpa: %v", err)
	}

	hpa2 := testutils.CreateTestHpa(testutils.TestNamespace, "test-hpa2", "non-existing-deployment", 1, 1, testutils.AppLabels)
	_, err = clientset.AutoscalingV2().HorizontalPodAutoscalers(testutils.TestNamespace).Create(context.TODO(), hpa2, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake Hpa: %v", err)
	}

	hpa3 := testutils.CreateTestHpa(testutils.TestNamespace, "test-hpa3", deploymentName, 1, 1, testutils.UsedLabels)
	_, err = clientset.AutoscalingV2().HorizontalPodAutoscalers(testutils.TestNamespace).Create(context.TODO(), hpa3, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake Hpa: %v", err)
	}

	hpa4 := testutils.CreateTestHpa(testutils.TestNamespace, "test-hpa4", "non-existing-deployment", 1, 1, testutils.UnusedLabels)
	_, err = clientset.AutoscalingV2().HorizontalPodAutoscalers(testutils.TestNamespace).Create(context.TODO(), hpa4, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake Hpa: %v", err)
	}

	return clientset
}

func createTestHpasWithOwnerReferences(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testutils.TestNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testutils.TestNamespace, err)
	}

	// HPA with ownerReferences (should be ignored when --ignore-owner-references is true)
	hpaWithOwner := testutils.CreateTestHpa(testutils.TestNamespace, "test-hpa-with-owner", "non-existing-deployment", 1, 1, testutils.AppLabels)
	hpaWithOwner.OwnerReferences = []v1.OwnerReference{
		{
			APIVersion: "autoscaling/v2",
			Kind:       "HorizontalPodAutoscaler",
			Name:       "test-parent-hpa",
			UID:        "test-uid",
		},
	}
	_, err = clientset.AutoscalingV2().HorizontalPodAutoscalers(testutils.TestNamespace).Create(context.TODO(), hpaWithOwner, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake HPA with ownerReferences: %v", err)
	}

	// HPA without ownerReferences (should be included)
	hpaWithoutOwner := testutils.CreateTestHpa(testutils.TestNamespace, "test-hpa-without-owner", "non-existing-deployment", 1, 1, testutils.AppLabels)
	_, err = clientset.AutoscalingV2().HorizontalPodAutoscalers(testutils.TestNamespace).Create(context.TODO(), hpaWithoutOwner, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake HPA without ownerReferences: %v", err)
	}

	return clientset
}

func TestExtractUnusedHpas(t *testing.T) {
	clientset := createTestHpas(t)

	unusedHpas, err := processNamespaceHpas(clientset, testutils.TestNamespace, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	if len(unusedHpas) != 2 {
		t.Errorf("Expected 1 unused HPA, got %d", len(unusedHpas))
	}

	if unusedHpas[0].Name != "test-hpa2" && unusedHpas[1].Name != "test-hpa4" {
		t.Errorf("Expected 'test-hpa2', 'test-hpa4', got %s, %s", unusedHpas[0], unusedHpas[1])
	}
}

func TestProcessNamespaceHpasWithOwnerReferences(t *testing.T) {
	clientset := createTestHpasWithOwnerReferences(t)

	// Test with --ignore-owner-references=false (default behavior)
	unusedHpas, err := processNamespaceHpas(clientset, testutils.TestNamespace, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	// Should include both HPAs (with and without ownerReferences)
	if len(unusedHpas) != 2 {
		t.Errorf("Expected 2 unused HPAs, got %d", len(unusedHpas))
	}

	// Test with --ignore-owner-references=true
	unusedHpas, err = processNamespaceHpas(clientset, testutils.TestNamespace, &filters.Options{IgnoreOwnerReferences: true}, common.Opts{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	// Should only include HPA without ownerReferences
	if len(unusedHpas) != 1 {
		t.Errorf("Expected 1 unused HPA when ignoring ownerReferences, got %d", len(unusedHpas))
	}

	if unusedHpas[0].Name != "test-hpa-without-owner" {
		t.Errorf("Expected 'test-hpa-without-owner', got %s", unusedHpas[0].Name)
	}
}

func TestGetUnusedHpasStructured(t *testing.T) {
	clientset := createTestHpas(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedHpas(&filters.Options{}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedHpasStructured: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		testutils.TestNamespace: {
			"Hpa": {
				"test-hpa2",
				"test-hpa4",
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

func TestGetUnusedHpasStructuredWithOwnerReferences(t *testing.T) {
	clientset := createTestHpasWithOwnerReferences(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	// Test with --ignore-owner-references=true
	output, err := GetUnusedHpas(&filters.Options{IgnoreOwnerReferences: true}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedHpasStructured: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		testutils.TestNamespace: {
			"Hpa": {
				"test-hpa-without-owner",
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
