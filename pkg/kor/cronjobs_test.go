package kor

import (
	"context"
	"testing"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
	clienttesting "k8s.io/client-go/testing"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

// createTestCronJobReferences creates a CronJob without any Pods, and for each kind of resource
// that a Pod template can refer to by name one that the CronJob uses and one that nothing uses.
func createTestCronJobReferences(t *testing.T) *fake.Clientset {
	t.Helper()

	cronJob := CreateTestCronJob(testNamespace, "backup", corev1.PodSpec{
		ServiceAccountName: "used-sa",
		PriorityClassName:  "used-pc",
		InitContainers: []corev1.Container{{
			Name: "init",
			EnvFrom: []corev1.EnvFromSource{
				{ConfigMapRef: &corev1.ConfigMapEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: "used-init-cm"}}},
				{SecretRef: &corev1.SecretEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: "used-init-secret"}}},
			},
		}},
		Containers: []corev1.Container{{
			Name: "backup",
			Env: []corev1.EnvVar{
				{Name: "HOST", ValueFrom: &corev1.EnvVarSource{ConfigMapKeyRef: &corev1.ConfigMapKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: "used-env-cm"}, Key: "host"}}},
				{Name: "PASSWORD", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: "used-env-secret"}, Key: "password"}}},
			},
		}},
		Volumes: []corev1.Volume{
			{Name: "scripts", VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{LocalObjectReference: corev1.LocalObjectReference{Name: "used-volume-cm"}}}},
			{Name: "key", VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: "used-volume-secret"}}},
			*CreateTestVolume("data", "used-pvc"),
		},
	})

	objects := []runtime.Object{
		&corev1.Namespace{ObjectMeta: v1.ObjectMeta{Name: testNamespace}},
		cronJob,
		CreateTestServiceAccount(testNamespace, "used-sa", AppLabels),
		CreateTestServiceAccount(testNamespace, "unused-sa", AppLabels),
		CreateTestPriorityClass("used-pc", 1000),
		CreateTestPriorityClass("unused-pc", 1000),
		CreateTestPVC(testNamespace, "used-pvc", AppLabels, ""),
		CreateTestPVC(testNamespace, "unused-pvc", AppLabels, ""),
	}
	for _, name := range []string{"used-init-cm", "used-env-cm", "used-volume-cm", "unused-cm"} {
		objects = append(objects, CreateTestConfigMap(testNamespace, name, AppLabels))
	}
	for _, name := range []string{"used-init-secret", "used-env-secret", "used-volume-secret", "unused-secret"} {
		objects = append(objects, CreateTestSecret(testNamespace, name, AppLabels))
	}
	return fake.NewClientset(objects...)
}

func TestResourcesOfCronJobsWithoutPodsAreUsed(t *testing.T) {
	tests := []struct {
		name     string
		find     func(kubernetes.Interface) ([]ResourceInfo, error)
		expected string
	}{
		{"ConfigMap", func(c kubernetes.Interface) ([]ResourceInfo, error) {
			return processNamespaceConfigMaps(c, testNamespace, &filters.Options{}, common.Opts{})
		}, "unused-cm"},
		{"Secret", func(c kubernetes.Interface) ([]ResourceInfo, error) {
			return processNamespaceSecret(c, testNamespace, nil, &filters.Options{}, common.Opts{})
		}, "unused-secret"},
		{"ServiceAccount", func(c kubernetes.Interface) ([]ResourceInfo, error) {
			return processNamespaceServiceAccounts(c, testNamespace, nil, &filters.Options{}, common.Opts{})
		}, "unused-sa"},
		{"PVC", func(c kubernetes.Interface) ([]ResourceInfo, error) {
			return processNamespacePVCs(c, testNamespace, &filters.Options{}, common.Opts{})
		}, "unused-pvc"},
		{"PriorityClass", func(c kubernetes.Interface) ([]ResourceInfo, error) {
			return processPriorityClasses(c, &filters.Options{})
		}, "unused-pc"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			unused, err := tt.find(createTestCronJobReferences(t))
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}
			if len(unused) != 1 || unused[0].Name != tt.expected {
				t.Errorf("Expected only %q to be unused, got %v", tt.expected, unused)
			}
		})
	}
}

func TestListPodsAndCronJobPodsWithoutAccessToCronJobs(t *testing.T) {
	clientset := fake.NewClientset(
		CreateTestPod(testNamespace, "test-pod", "test-sa", nil, AppLabels),
		CreateTestCronJob(testNamespace, "backup", corev1.PodSpec{ServiceAccountName: "used-sa"}),
	)
	forbidden := true
	clientset.PrependReactor("list", "cronjobs", func(clienttesting.Action) (bool, runtime.Object, error) {
		if forbidden {
			return true, nil, apierrors.NewForbidden(batchv1.Resource("cronjobs"), "", nil)
		}
		return true, nil, apierrors.NewInternalError(context.DeadlineExceeded)
	})

	pods, err := listPodsAndCronJobPods(context.Background(), clientset, testNamespace)
	if err != nil {
		t.Fatalf("Expected no error without access to CronJobs, got %v", err)
	}
	if len(pods) != 1 || pods[0].Name != "test-pod" {
		t.Errorf("Expected only the Pod, got %v", pods)
	}

	forbidden = false
	if _, err := listPodsAndCronJobPods(context.Background(), clientset, testNamespace); err == nil {
		t.Error("Expected other errors to be returned")
	}
}
