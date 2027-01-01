package kor

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

func createTestPVs(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	pv1 := CreateTestPV("test-pv1", "Bound", AppLabels, "test-sc1")
	_, err := clientset.CoreV1().PersistentVolumes().Create(context.TODO(), pv1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "PV", err)
	}

	pv2 := CreateTestPV("test-pv2", "Available", AppLabels, "test-sc1")
	_, err = clientset.CoreV1().PersistentVolumes().Create(context.TODO(), pv2, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "PV", err)
	}

	pv3 := CreateTestPV("test-pv3", "Bound", UsedLabels, "test-sc1")
	_, err = clientset.CoreV1().PersistentVolumes().Create(context.TODO(), pv3, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "PV", err)
	}

	pv4 := CreateTestPV("test-pv4", "Available", UnusedLabels, "test-sc1")
	_, err = clientset.CoreV1().PersistentVolumes().Create(context.TODO(), pv4, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "PV", err)
	}

	return clientset
}

func TestProcessPVs(t *testing.T) {
	clientset := createTestPVs(t)
	usedPVs, err := processPVs(clientset, &filters.Options{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	if len(usedPVs) != 2 {
		t.Errorf("Expected 2 used PV, got %d", len(usedPVs))
	}

	if usedPVs[0].Name != "test-pv2" && usedPVs[1].Name != "test-pv3" {
		t.Errorf("Expected 'test-pv2', got %s", usedPVs[0])
	}
}

func TestGetUnusedPVs(t *testing.T) {
	clientset := createTestPVs(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedPVs(&filters.Options{}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedPVs: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		"": {
			"Pv": {
				"test-pv2",
				"test-pv4",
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
