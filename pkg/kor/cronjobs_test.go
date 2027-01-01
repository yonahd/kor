package kor

import (
	"context"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
	clienttesting "k8s.io/client-go/testing"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

// createTestWorkloadReferences creates a workload without any Pods, and for each kind of resource
// that a Pod template can refer to by name one that the workload uses and one that nothing uses.
func createTestWorkloadReferences(t *testing.T, workload func(corev1.PodSpec) runtime.Object) *fake.Clientset {
	t.Helper()

	podSpec := corev1.PodSpec{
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
	}

	objects := []runtime.Object{
		&corev1.Namespace{ObjectMeta: v1.ObjectMeta{Name: testNamespace}},
		workload(podSpec),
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

func TestResourcesOfWorkloadsWithoutPodsAreUsed(t *testing.T) {
	workloads := []struct {
		name  string
		build func(corev1.PodSpec) runtime.Object
	}{
		{"Deployment", func(spec corev1.PodSpec) runtime.Object {
			deployment := CreateTestDeployment(testNamespace, "app", 0, AppLabels)
			deployment.Spec.Template.Spec = spec
			return deployment
		}},
		{"StatefulSet", func(spec corev1.PodSpec) runtime.Object {
			statefulSet := CreateTestStatefulSet(testNamespace, "db", 0, AppLabels)
			statefulSet.Spec.Template.Spec = spec
			return statefulSet
		}},
		{"DaemonSet", func(spec corev1.PodSpec) runtime.Object {
			daemonSet := CreateTestDaemonSet(testNamespace, "agent", AppLabels, &appsv1.DaemonSetStatus{})
			daemonSet.Spec.Template.Spec = spec
			return daemonSet
		}},
		{"Job", func(spec corev1.PodSpec) runtime.Object {
			job := CreateTestJob(testNamespace, "migrate", &batchv1.JobStatus{}, AppLabels)
			job.Spec.Template.Spec = spec
			return job
		}},
		{"CronJob", func(spec corev1.PodSpec) runtime.Object {
			return CreateTestCronJob(testNamespace, "backup", spec)
		}},
	}

	resources := []struct {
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

	for _, workload := range workloads {
		t.Run(workload.name, func(t *testing.T) {
			for _, resource := range resources {
				t.Run(resource.name, func(t *testing.T) {
					unused, err := resource.find(createTestWorkloadReferences(t, workload.build))
					if err != nil {
						t.Fatalf("Expected no error, got %v", err)
					}
					if len(unused) != 1 || unused[0].Name != resource.expected {
						t.Errorf("Expected only %q to be unused, got %v", resource.expected, unused)
					}
				})
			}
		})
	}
}

func TestListPodsAndTemplatePodsAccessErrors(t *testing.T) {
	newClientset := func() *fake.Clientset {
		deployment := CreateTestDeployment(testNamespace, "app", 0, AppLabels)
		deployment.Spec.Template.Spec = corev1.PodSpec{ServiceAccountName: "deployment-sa"}

		statefulSet := CreateTestStatefulSet(testNamespace, "db", 0, AppLabels)
		statefulSet.Spec.Template.Spec = corev1.PodSpec{ServiceAccountName: "statefulset-sa"}

		daemonSet := CreateTestDaemonSet(testNamespace, "agent", AppLabels, &appsv1.DaemonSetStatus{})
		daemonSet.Spec.Template.Spec = corev1.PodSpec{ServiceAccountName: "daemonset-sa"}

		job := CreateTestJob(testNamespace, "migrate", &batchv1.JobStatus{}, AppLabels)
		job.Spec.Template.Spec = corev1.PodSpec{ServiceAccountName: "job-sa"}

		return fake.NewClientset(
			CreateTestPod(testNamespace, "test-pod", "pod-sa", nil, AppLabels),
			deployment,
			statefulSet,
			daemonSet,
			job,
			CreateTestCronJob(testNamespace, "backup", corev1.PodSpec{ServiceAccountName: "cronjob-sa"}),
		)
	}

	allServiceAccounts := []string{"pod-sa", "deployment-sa", "statefulset-sa", "daemonset-sa", "job-sa", "cronjob-sa"}

	tests := []struct {
		resource              string
		groupResource         schema.GroupResource
		skippedServiceAccount string
		errPrefix             string
	}{
		{"deployments", appsv1.Resource("deployments"), "deployment-sa", "failed to list Deployments:"},
		{"statefulsets", appsv1.Resource("statefulsets"), "statefulset-sa", "failed to list StatefulSets:"},
		{"daemonsets", appsv1.Resource("daemonsets"), "daemonset-sa", "failed to list DaemonSets:"},
		{"jobs", batchv1.Resource("jobs"), "job-sa", "failed to list Jobs:"},
		{"cronjobs", batchv1.Resource("cronjobs"), "cronjob-sa", "failed to list CronJobs:"},
	}

	for _, tt := range tests {
		t.Run(tt.resource, func(t *testing.T) {
			clientset := newClientset()
			forbidden := true
			clientset.PrependReactor("list", tt.resource, func(clienttesting.Action) (bool, runtime.Object, error) {
				if forbidden {
					return true, nil, apierrors.NewForbidden(tt.groupResource, "", nil)
				}
				return true, nil, apierrors.NewInternalError(context.DeadlineExceeded)
			})

			pods, err := listPodsAndTemplatePods(context.Background(), clientset, testNamespace)
			if err != nil {
				t.Fatalf("Expected no error when %s is forbidden, got %v", tt.resource, err)
			}

			var gotServiceAccounts []string
			for _, pod := range pods {
				gotServiceAccounts = append(gotServiceAccounts, pod.Spec.ServiceAccountName)
			}
			wantServiceAccounts := slices.DeleteFunc(slices.Clone(allServiceAccounts), func(name string) bool {
				return name == tt.skippedServiceAccount
			})
			if !slices.Equal(gotServiceAccounts, wantServiceAccounts) {
				t.Errorf("Expected ServiceAccounts %v, got %v", wantServiceAccounts, gotServiceAccounts)
			}

			forbidden = false
			_, err = listPodsAndTemplatePods(context.Background(), clientset, testNamespace)
			if err == nil {
				t.Fatalf("Expected error when listing %s fails", tt.resource)
			}
			if !strings.HasPrefix(err.Error(), tt.errPrefix) {
				t.Errorf("Expected error starting with %q, got %q", tt.errPrefix, err.Error())
			}
			if !apierrors.IsInternalError(err) {
				t.Errorf("Expected wrapped internal error, got %v", err)
			}
		})
	}
}

func TestStatefulSetVolumeClaimTemplatesOverridePodVolumes(t *testing.T) {
	statefulSet := createTestStatefulSetWithClaims(testNamespace, "db", 0, "data", "config", "secret")
	statefulSet.Spec.Template.Spec.Volumes = []corev1.Volume{
		*CreateTestVolume("data", "legacy-data"),
		{Name: "config", VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{LocalObjectReference: corev1.LocalObjectReference{Name: "overridden-cm"}}}},
		{Name: "secret", VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: "overridden-secret"}}},
		*CreateTestVolume("shared", "shared-pvc"),
	}

	clientset := fake.NewClientset(
		&corev1.Namespace{ObjectMeta: v1.ObjectMeta{Name: testNamespace}},
		statefulSet,
		CreateTestPVC(testNamespace, "legacy-data", AppLabels, ""),
		CreateTestPVC(testNamespace, "data-db-0", AppLabels, ""),
		CreateTestPVC(testNamespace, "shared-pvc", AppLabels, ""),
		CreateTestConfigMap(testNamespace, "overridden-cm", AppLabels),
		CreateTestSecret(testNamespace, "overridden-secret", AppLabels),
	)

	tests := []struct {
		name     string
		find     func(kubernetes.Interface) ([]ResourceInfo, error)
		expected string
	}{
		{"PVC", func(c kubernetes.Interface) ([]ResourceInfo, error) {
			return processNamespacePVCs(c, testNamespace, &filters.Options{}, common.Opts{})
		}, "legacy-data"},
		{"ConfigMap", func(c kubernetes.Interface) ([]ResourceInfo, error) {
			return processNamespaceConfigMaps(c, testNamespace, &filters.Options{}, common.Opts{})
		}, "overridden-cm"},
		{"Secret", func(c kubernetes.Interface) ([]ResourceInfo, error) {
			return processNamespaceSecret(c, testNamespace, nil, &filters.Options{}, common.Opts{})
		}, "overridden-secret"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			unused, err := tt.find(clientset)
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}
			if len(unused) != 1 || unused[0].Name != tt.expected {
				t.Errorf("Expected only %q to be unused, got %v", tt.expected, unused)
			}
		})
	}
}
