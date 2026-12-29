package resources

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/kubernetes/scheme"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/testutils"
)

func createTestConfigmaps(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{Name: testutils.TestNamespace},
	}, metav1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testutils.TestNamespace, err)
	}

	configmap1 := testutils.CreateTestConfigmap(testutils.TestNamespace, "configmap-1", testutils.AppLabels)
	_, err = clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Create(context.TODO(), configmap1, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake configmap: %v", err)
	}

	configmap2 := testutils.CreateTestConfigmap(testutils.TestNamespace, "configmap-2", testutils.AppLabels)
	_, err = clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Create(context.TODO(), configmap2, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake configmap: %v", err)
	}

	configmap3 := testutils.CreateTestConfigmap(testutils.TestNamespace, "configmap-3", testutils.AppLabels)
	_, err = clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Create(context.TODO(), configmap3, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake configmap: %v", err)
	}

	configmap4 := testutils.CreateTestConfigmap(testutils.TestNamespace, "configmap-4", testutils.UsedLabels)
	_, err = clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Create(context.TODO(), configmap4, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake configmap: %v", err)
	}

	configmap5 := testutils.CreateTestConfigmap(testutils.TestNamespace, "configmap-5", testutils.UnusedLabels)
	_, err = clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Create(context.TODO(), configmap5, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake configmap: %v", err)
	}

	configmap6 := testutils.CreateTestConfigmap(testutils.TestNamespace, "configmap-6", testutils.AppLabels)
	_, err = clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Create(context.TODO(), configmap6, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake configmap: %v", err)
	}

	pod1 := testutils.CreateTestPod(testutils.TestNamespace, "pod-1", "", []corev1.Volume{
		{
			Name:         "vol-1",
			VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{LocalObjectReference: corev1.LocalObjectReference{Name: configmap1.Name}}},
		},
	}, testutils.AppLabels)

	pod2 := testutils.CreateTestPod(testutils.TestNamespace, "pod-2", "", nil, testutils.AppLabels)
	pod2.Spec.Containers = []corev1.Container{
		{
			Env: []corev1.EnvVar{
				{
					Name:      "ENV_VAR_1",
					ValueFrom: &corev1.EnvVarSource{ConfigMapKeyRef: &corev1.ConfigMapKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: configmap1.Name}}},
				},
			},
		},
	}

	pod3 := testutils.CreateTestPod(testutils.TestNamespace, "pod-3", "", nil, testutils.AppLabels)
	pod3.Spec.Containers = []corev1.Container{
		{
			EnvFrom: []corev1.EnvFromSource{
				{ConfigMapRef: &corev1.ConfigMapEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: configmap2.Name}}},
			},
		},
	}

	pod4 := testutils.CreateTestPod(testutils.TestNamespace, "pod-4", "", nil, testutils.AppLabels)
	pod4.Spec.InitContainers = []corev1.Container{
		{
			Env: []corev1.EnvVar{
				{
					Name:      "INIT_ENV_VAR_1",
					ValueFrom: &corev1.EnvVarSource{ConfigMapKeyRef: &corev1.ConfigMapKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: configmap2.Name}}},
				},
			},
		},
	}

	pod5 := testutils.CreateTestPod(testutils.TestNamespace, "pod-5", "", nil, testutils.AppLabels)
	pod5.Spec.InitContainers = []corev1.Container{
		{
			EnvFrom: []corev1.EnvFromSource{
				{
					ConfigMapRef: &corev1.ConfigMapEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: configmap6.Name}},
				},
			},
		},
	}

	_, err = clientset.CoreV1().Pods(testutils.TestNamespace).Create(context.TODO(), pod1, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake pod: %v", err)
	}

	_, err = clientset.CoreV1().Pods(testutils.TestNamespace).Create(context.TODO(), pod2, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake pod: %v", err)
	}

	_, err = clientset.CoreV1().Pods(testutils.TestNamespace).Create(context.TODO(), pod3, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake pod: %v", err)
	}

	_, err = clientset.CoreV1().Pods(testutils.TestNamespace).Create(context.TODO(), pod4, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake pod: %v", err)
	}

	_, err = clientset.CoreV1().Pods(testutils.TestNamespace).Create(context.TODO(), pod5, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake pod: %v", err)
	}

	return clientset
}

func TestRetrieveConfigMapNames(t *testing.T) {
	clientset := createTestConfigmaps(t)

	configMapNames, _, err := retrieveConfigMapNames(clientset, testutils.TestNamespace, &filters.Options{})

	if err != nil {
		t.Fatalf("Error retrieving configmap names: %v", err)
	}

	expectedConfigMapNames := []string{
		"configmap-1",
		"configmap-2",
		"configmap-3",
		"configmap-6",
	}
	if !equalSlices(configMapNames, expectedConfigMapNames) {
		t.Errorf("Expected configmap names %v, got %v", expectedConfigMapNames, configMapNames)
	}
}

func TestProcessNamespaceCM(t *testing.T) {
	clientset := createTestConfigmaps(t)

	diff, err := processNamespaceCM(clientset, noServiceMonitors(), testutils.TestNamespace, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Fatalf("Error processing namespace CM: %v", err)
	}

	unusedConfigmaps := []core.ResourceInfo{
		{Name: "configmap-3", Reason: "ConfigMap is not used in any pod or container"},
		{Name: "configmap-5", Reason: "Marked with unused label"},
	}
	if !equalResourceInfoSlices(diff, unusedConfigmaps) {
		t.Errorf("Expected diff %v, got %v", unusedConfigmaps, diff)
	}
}

func TestRetrieveUsedCM(t *testing.T) {
	clientset := createTestConfigmaps(t)

	volumesCM, envCM, envFromCM, envFromInitContainerCM, err := retrieveUsedCM(context.Background(), clientset, testutils.TestNamespace)

	if err != nil {
		t.Fatalf("Error retrieving used ConfigMaps: %v", err)
	}

	expectedVolumesCM := []string{
		"configmap-1",
	}
	if !equalSlices(volumesCM, expectedVolumesCM) {
		t.Errorf("Expected volume configmaps %v, got %v", expectedVolumesCM, volumesCM)
	}

	expectedEnvCM := []string{"configmap-1"}
	if !equalSlices(envCM, expectedEnvCM) {
		t.Errorf("Expected env configmaps %v, got %v", expectedEnvCM, envCM)
	}

	expectedEnvFromCM := []string{"configmap-2"}
	if !equalSlices(envFromCM, expectedEnvFromCM) {
		t.Errorf("Expected envFrom configmaps %v, got %v", expectedEnvFromCM, envFromCM)
	}

	expectedEnvFromInitContainerCM := []string{"configmap-2", "configmap-6"}
	if !equalSlices(envFromInitContainerCM, expectedEnvFromInitContainerCM) {
		t.Errorf("Expected initContainer env configmaps %v, got %v", expectedEnvFromInitContainerCM, envFromInitContainerCM)
	}
}

func TestProcessNamespaceCMInitContainerVolumeMountName(t *testing.T) {
	clientset := fake.NewClientset()

	mounted := testutils.CreateTestConfigmap(testutils.TestNamespace, "app-settings", testutils.AppLabels)
	orphan := testutils.CreateTestConfigmap(testutils.TestNamespace, "config", testutils.AppLabels)

	pod := testutils.CreateTestPod(testutils.TestNamespace, "init-pod", "", []corev1.Volume{
		{
			Name: "config",
			VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{
				LocalObjectReference: corev1.LocalObjectReference{Name: mounted.Name},
			}},
		},
	}, testutils.AppLabels)
	pod.Spec.InitContainers = []corev1.Container{
		{
			Name:         "init",
			VolumeMounts: []corev1.VolumeMount{{Name: "config", MountPath: "/etc/app"}},
		},
	}

	if _, err := clientset.CoreV1().Pods(testutils.TestNamespace).Create(context.TODO(), pod, metav1.CreateOptions{}); err != nil {
		t.Fatalf("Error creating fake pod: %v", err)
	}
	for _, cm := range []*corev1.ConfigMap{mounted, orphan} {
		if _, err := clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Create(context.TODO(), cm, metav1.CreateOptions{}); err != nil {
			t.Fatalf("Error creating fake configmap: %v", err)
		}
	}

	unusedConfigmaps, err := processNamespaceCM(clientset, noServiceMonitors(), testutils.TestNamespace, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused ConfigMaps: %v", err)
	}

	if core.ResourceInfoContains(unusedConfigmaps, mounted.Name) {
		t.Errorf("Expected %s to be used through the pod volume", mounted.Name)
	}
	if !core.ResourceInfoContains(unusedConfigmaps, orphan.Name) {
		t.Errorf("Expected %s to be reported as unused: it only shares its name with an init container volume mount", orphan.Name)
	}
}

func TestGetUnusedConfigmapsEphemeralContainerEnv(t *testing.T) {
	keyRef := testutils.CreateTestConfigmap(testutils.TestNamespace, "debug-key-ref", testutils.AppLabels)
	keyRef.Data = map[string]string{"mode": "verbose"}
	envFrom := testutils.CreateTestConfigmap(testutils.TestNamespace, "debug-env-from", testutils.AppLabels)
	envFrom.Data = map[string]string{"DEBUG_LEVEL": "1"}
	orphan := testutils.CreateTestConfigmap(testutils.TestNamespace, "unreferenced", testutils.AppLabels)
	pod := testutils.CreateTestPod(testutils.TestNamespace, "debugged-pod", "", nil, testutils.AppLabels)
	pod.Spec.Containers = []corev1.Container{{Name: "app", Image: "busybox"}}
	pod.Spec.EphemeralContainers = []corev1.EphemeralContainer{
		{EphemeralContainerCommon: corev1.EphemeralContainerCommon{
			Name:  "debugger",
			Image: "busybox",
			Env: []corev1.EnvVar{{
				Name: "DEBUG_MODE",
				ValueFrom: &corev1.EnvVarSource{ConfigMapKeyRef: &corev1.ConfigMapKeySelector{
					LocalObjectReference: corev1.LocalObjectReference{Name: keyRef.Name},
					Key:                  "mode",
				}},
			}},
			EnvFrom: []corev1.EnvFromSource{{
				ConfigMapRef: &corev1.ConfigMapEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: envFrom.Name}},
			}},
		}},
	}
	clientset := fake.NewClientset(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: testutils.TestNamespace}}, pod, keyRef, envFrom, orphan)

	output, err := GetUnusedConfigmaps(&filters.Options{}, clientset, testutils.CreateTestServiceMonitorClient(), "json", common.Opts{GroupBy: "namespace"})
	if err != nil {
		t.Fatalf("Error retrieving unused ConfigMaps: %v", err)
	}
	var got map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &got); err != nil {
		t.Fatalf("Error unmarshaling unused ConfigMaps: %v", err)
	}
	if unused := got[testutils.TestNamespace]["ConfigMap"]; !reflect.DeepEqual(unused, []string{orphan.Name}) {
		t.Errorf("Expected only %s to be unused, got %v", orphan.Name, unused)
	}
}

func TestGetUnusedConfigmapsStructured(t *testing.T) {
	clientset := createTestConfigmaps(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedConfigmaps(&filters.Options{}, clientset, testutils.CreateTestServiceMonitorClient(), "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedConfigmapsStructured: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		testutils.TestNamespace: {
			"ConfigMap": {
				"configmap-3",
				"configmap-5",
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

func TestFilterOwnerReferencedConfigMaps(t *testing.T) {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{Name: testutils.TestNamespace},
	}, metav1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testutils.TestNamespace, err)
	}

	// Create two configmaps - one owned by deployment, one standalone
	// ConfigMap owned by deployment
	ownedConfigMap := testutils.CreateTestConfigmap(testutils.TestNamespace, "owned-configmap", testutils.AppLabels)
	// Add owner reference to deployment
	ownedConfigMap.OwnerReferences = []metav1.OwnerReference{
		{
			Kind: "Deployment",
			Name: "test-deployment",
		},
	}

	// Standalone ConfigMap
	standaloneConfigMap := testutils.CreateTestConfigmap(testutils.TestNamespace, "standalone-configmap", testutils.AppLabels)

	_, err = clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Create(context.TODO(), ownedConfigMap, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake configmap: %v", err)
	}

	_, err = clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Create(context.TODO(), standaloneConfigMap, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake configmap: %v", err)
	}

	// Test without filter - should return both
	filterOptsNoSkip := &filters.Options{IgnoreOwnerReferences: false}
	unusedWithoutFilter, err := processNamespaceCM(clientset, noServiceMonitors(), testutils.TestNamespace, filterOptsNoSkip, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused configmaps: %v", err)
	}

	if len(unusedWithoutFilter) != 2 {
		t.Errorf("Expected 2 unused ConfigMap objects without filter, got %d", len(unusedWithoutFilter))
	}

	// Test with filter - should return only standalone
	filterOptsWithSkip := &filters.Options{IgnoreOwnerReferences: true}
	unusedWithFilter, err := processNamespaceCM(clientset, noServiceMonitors(), testutils.TestNamespace, filterOptsWithSkip, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused configmaps: %v", err)
	}

	if len(unusedWithFilter) != 1 {
		t.Errorf("Expected 1 unused ConfigMap object with filter, got %d", len(unusedWithFilter))
	}

	if unusedWithFilter[0].Name != "standalone-configmap" {
		t.Errorf("Expected standalone-configmap to be unused, got %s", unusedWithFilter[0].Name)
	}
}

func init() {
	scheme.Scheme = runtime.NewScheme()
	_ = appsv1.AddToScheme(scheme.Scheme)
}
