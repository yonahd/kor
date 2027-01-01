package kor

import (
	"context"
	"testing"

	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/yonahd/kor/pkg/filters"
)

func TestProcessRuntimeClasses(t *testing.T) {
	clientset := fake.NewSimpleClientset()

	for _, name := range []string{"used-pod", "used-deploy", "unused"} {
		if _, err := clientset.NodeV1().RuntimeClasses().Create(context.TODO(), CreateTestRuntimeClass(name, "runc"), v1.CreateOptions{}); err != nil {
			t.Fatalf("Error creating fake RuntimeClass: %v", err)
		}
	}

	pod := CreateTestPod(testNamespace, "test-pod", "", nil, AppLabels)
	podRC := "used-pod"
	pod.Spec.RuntimeClassName = &podRC
	if _, err := clientset.CoreV1().Pods(testNamespace).Create(context.TODO(), pod, v1.CreateOptions{}); err != nil {
		t.Fatalf("Error creating fake Pod: %v", err)
	}

	deploy := CreateTestDeployment(testNamespace, "test-deploy", 0, AppLabels)
	deployRC := "used-deploy"
	deploy.Spec.Template.Spec.RuntimeClassName = &deployRC
	if _, err := clientset.AppsV1().Deployments(testNamespace).Create(context.TODO(), deploy, v1.CreateOptions{}); err != nil {
		t.Fatalf("Error creating fake Deployment: %v", err)
	}

	got, err := processRuntimeClasses(clientset, &filters.Options{})
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].Name != "unused" {
		t.Errorf("Expected only 'unused' RuntimeClass, got %v", got)
	}
}
