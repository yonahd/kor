package kor

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/kubernetes/scheme"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

func createTestHPAs(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testNamespace, err)
	}

	deploymentName := "test-deployment"

	deployment1 := CreateTestDeployment(testNamespace, deploymentName, 1, AppLabels)

	_, err = clientset.AppsV1().Deployments(testNamespace).Create(context.TODO(), deployment1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake Deployment: %v", err)
	}

	hpa1 := CreateTestHPA(testNamespace, "test-hpa1", deploymentName, 1, 1, AppLabels)
	_, err = clientset.AutoscalingV2().HorizontalPodAutoscalers(testNamespace).Create(context.TODO(), hpa1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake HPA: %v", err)
	}

	hpa2 := CreateTestHPA(testNamespace, "test-hpa2", "non-existing-deployment", 1, 1, AppLabels)
	_, err = clientset.AutoscalingV2().HorizontalPodAutoscalers(testNamespace).Create(context.TODO(), hpa2, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake HPA: %v", err)
	}

	hpa3 := CreateTestHPA(testNamespace, "test-hpa3", deploymentName, 1, 1, UsedLabels)
	_, err = clientset.AutoscalingV2().HorizontalPodAutoscalers(testNamespace).Create(context.TODO(), hpa3, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake HPA: %v", err)
	}

	hpa4 := CreateTestHPA(testNamespace, "test-hpa4", "non-existing-deployment", 1, 1, UnusedLabels)
	_, err = clientset.AutoscalingV2().HorizontalPodAutoscalers(testNamespace).Create(context.TODO(), hpa4, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake HPA: %v", err)
	}

	return clientset
}

func createTestHPAsWithOwnerReferences(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testNamespace, err)
	}

	// HPA with ownerReferences (should be ignored when --ignore-owner-references is true)
	hpaWithOwner := CreateTestHPA(testNamespace, "test-hpa-with-owner", "non-existing-deployment", 1, 1, AppLabels)
	hpaWithOwner.OwnerReferences = []v1.OwnerReference{
		{
			APIVersion: "autoscaling/v2",
			Kind:       "HorizontalPodAutoscaler",
			Name:       "test-parent-hpa",
			UID:        "test-uid",
		},
	}
	_, err = clientset.AutoscalingV2().HorizontalPodAutoscalers(testNamespace).Create(context.TODO(), hpaWithOwner, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake HPA with ownerReferences: %v", err)
	}

	// HPA without ownerReferences (should be included)
	hpaWithoutOwner := CreateTestHPA(testNamespace, "test-hpa-without-owner", "non-existing-deployment", 1, 1, AppLabels)
	_, err = clientset.AutoscalingV2().HorizontalPodAutoscalers(testNamespace).Create(context.TODO(), hpaWithoutOwner, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake HPA without ownerReferences: %v", err)
	}

	return clientset
}

func TestExtractUnusedHPAs(t *testing.T) {
	clientset := createTestHPAs(t)

	unusedHPAs, err := processNamespaceHPAs(clientset, testNamespace, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	if len(unusedHPAs) != 2 {
		t.Errorf("Expected 1 unused HPA, got %d", len(unusedHPAs))
	}

	if unusedHPAs[0].Name != "test-hpa2" && unusedHPAs[1].Name != "test-hpa4" {
		t.Errorf("Expected 'test-hpa2', 'test-hpa4', got %s, %s", unusedHPAs[0], unusedHPAs[1])
	}
}

func TestProcessNamespaceHPAsWithOwnerReferences(t *testing.T) {
	clientset := createTestHPAsWithOwnerReferences(t)

	// Test with --ignore-owner-references=false (default behavior)
	unusedHPAs, err := processNamespaceHPAs(clientset, testNamespace, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	// Should include both HPAs (with and without ownerReferences)
	if len(unusedHPAs) != 2 {
		t.Errorf("Expected 2 unused HPAs, got %d", len(unusedHPAs))
	}

	// Test with --ignore-owner-references=true
	unusedHPAs, err = processNamespaceHPAs(clientset, testNamespace, &filters.Options{IgnoreOwnerReferences: true}, common.Opts{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	// Should only include HPA without ownerReferences
	if len(unusedHPAs) != 1 {
		t.Errorf("Expected 1 unused HPA when ignoring ownerReferences, got %d", len(unusedHPAs))
	}

	if unusedHPAs[0].Name != "test-hpa-without-owner" {
		t.Errorf("Expected 'test-hpa-without-owner', got %s", unusedHPAs[0].Name)
	}
}

func TestGetUnusedHPAsStructured(t *testing.T) {
	clientset := createTestHPAs(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedHPAs(&filters.Options{}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedHpasStructured: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		testNamespace: {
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

func TestGetUnusedHPAsStructuredWithOwnerReferences(t *testing.T) {
	clientset := createTestHPAsWithOwnerReferences(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	// Test with --ignore-owner-references=true
	output, err := GetUnusedHPAs(&filters.Options{IgnoreOwnerReferences: true}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedHpasStructured: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		testNamespace: {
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
