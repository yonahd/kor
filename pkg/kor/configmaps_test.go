package kor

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
	"github.com/yonahd/kor/pkg/filters"
)

func createTestConfigMaps(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{Name: testNamespace},
	}, metav1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testNamespace, err)
	}

	configMap1 := CreateTestConfigMap(testNamespace, "configmap-1", AppLabels)
	_, err = clientset.CoreV1().ConfigMaps(testNamespace).Create(context.TODO(), configMap1, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ConfigMap: %v", err)
	}

	configMap2 := CreateTestConfigMap(testNamespace, "configmap-2", AppLabels)
	_, err = clientset.CoreV1().ConfigMaps(testNamespace).Create(context.TODO(), configMap2, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ConfigMap: %v", err)
	}

	configMap3 := CreateTestConfigMap(testNamespace, "configmap-3", AppLabels)
	_, err = clientset.CoreV1().ConfigMaps(testNamespace).Create(context.TODO(), configMap3, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ConfigMap: %v", err)
	}

	configMap4 := CreateTestConfigMap(testNamespace, "configmap-4", UsedLabels)
	_, err = clientset.CoreV1().ConfigMaps(testNamespace).Create(context.TODO(), configMap4, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ConfigMap: %v", err)
	}

	configMap5 := CreateTestConfigMap(testNamespace, "configmap-5", UnusedLabels)
	_, err = clientset.CoreV1().ConfigMaps(testNamespace).Create(context.TODO(), configMap5, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ConfigMap: %v", err)
	}

	configMap6 := CreateTestConfigMap(testNamespace, "configmap-6", AppLabels)
	_, err = clientset.CoreV1().ConfigMaps(testNamespace).Create(context.TODO(), configMap6, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ConfigMap: %v", err)
	}

	pod1 := CreateTestPod(testNamespace, "pod-1", "", []corev1.Volume{
		{
			Name:         "vol-1",
			VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{LocalObjectReference: corev1.LocalObjectReference{Name: configMap1.Name}}},
		},
	}, AppLabels)

	pod2 := CreateTestPod(testNamespace, "pod-2", "", nil, AppLabels)
	pod2.Spec.Containers = []corev1.Container{
		{
			Env: []corev1.EnvVar{
				{
					Name:      "ENV_VAR_1",
					ValueFrom: &corev1.EnvVarSource{ConfigMapKeyRef: &corev1.ConfigMapKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: configMap1.Name}}},
				},
			},
		},
	}

	pod3 := CreateTestPod(testNamespace, "pod-3", "", nil, AppLabels)
	pod3.Spec.Containers = []corev1.Container{
		{
			EnvFrom: []corev1.EnvFromSource{
				{ConfigMapRef: &corev1.ConfigMapEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: configMap2.Name}}},
			},
		},
	}

	pod4 := CreateTestPod(testNamespace, "pod-4", "", nil, AppLabels)
	pod4.Spec.InitContainers = []corev1.Container{
		{
			Env: []corev1.EnvVar{
				{
					Name:      "INIT_ENV_VAR_1",
					ValueFrom: &corev1.EnvVarSource{ConfigMapKeyRef: &corev1.ConfigMapKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: configMap2.Name}}},
				},
			},
		},
	}

	pod5 := CreateTestPod(testNamespace, "pod-5", "", nil, AppLabels)
	pod5.Spec.InitContainers = []corev1.Container{
		{
			EnvFrom: []corev1.EnvFromSource{
				{
					ConfigMapRef: &corev1.ConfigMapEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: configMap6.Name}},
				},
			},
		},
	}

	_, err = clientset.CoreV1().Pods(testNamespace).Create(context.TODO(), pod1, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake Pod: %v", err)
	}

	_, err = clientset.CoreV1().Pods(testNamespace).Create(context.TODO(), pod2, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake Pod: %v", err)
	}

	_, err = clientset.CoreV1().Pods(testNamespace).Create(context.TODO(), pod3, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake Pod: %v", err)
	}

	_, err = clientset.CoreV1().Pods(testNamespace).Create(context.TODO(), pod4, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake Pod: %v", err)
	}

	_, err = clientset.CoreV1().Pods(testNamespace).Create(context.TODO(), pod5, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake Pod: %v", err)
	}

	return clientset
}

func TestRetrieveConfigMapNames(t *testing.T) {
	clientset := createTestConfigMaps(t)

	configMapNames, _, err := retrieveConfigMapNames(clientset, testNamespace, &filters.Options{})

	if err != nil {
		t.Fatalf("Error retrieving ConfigMap names: %v", err)
	}

	expectedConfigMapNames := []string{
		"configmap-1",
		"configmap-2",
		"configmap-3",
		"configmap-6",
	}
	if !equalSlices(configMapNames, expectedConfigMapNames) {
		t.Errorf("Expected ConfigMap names %v, got %v", expectedConfigMapNames, configMapNames)
	}
}

func TestProcessNamespaceConfigMaps(t *testing.T) {
	clientset := createTestConfigMaps(t)

	diff, err := processNamespaceConfigMaps(clientset, testNamespace, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Fatalf("Error processing the ConfigMaps of the namespace: %v", err)
	}

	unusedConfigMaps := []ResourceInfo{
		{Name: "configmap-3", Reason: "ConfigMap is not used in any Pod or container"},
		{Name: "configmap-5", Reason: "Marked with unused label"},
	}
	if !equalResourceInfoSlices(diff, unusedConfigMaps) {
		t.Errorf("Expected diff %v, got %v", unusedConfigMaps, diff)
	}
}

func TestRetrieveUsedConfigMaps(t *testing.T) {
	clientset := createTestConfigMaps(t)

	volumeConfigMaps, envConfigMaps, envFromConfigMaps, envFromInitContainerConfigMaps, err := retrieveUsedConfigMaps(context.Background(), clientset, testNamespace)

	if err != nil {
		t.Fatalf("Error retrieving used ConfigMaps: %v", err)
	}

	expectedVolumeConfigMaps := []string{
		"configmap-1",
	}
	if !equalSlices(volumeConfigMaps, expectedVolumeConfigMaps) {
		t.Errorf("Expected volume ConfigMaps %v, got %v", expectedVolumeConfigMaps, volumeConfigMaps)
	}

	expectedEnvConfigMaps := []string{"configmap-1"}
	if !equalSlices(envConfigMaps, expectedEnvConfigMaps) {
		t.Errorf("Expected env ConfigMaps %v, got %v", expectedEnvConfigMaps, envConfigMaps)
	}

	expectedEnvFromConfigMaps := []string{"configmap-2"}
	if !equalSlices(envFromConfigMaps, expectedEnvFromConfigMaps) {
		t.Errorf("Expected envFrom ConfigMaps %v, got %v", expectedEnvFromConfigMaps, envFromConfigMaps)
	}

	expectedEnvFromInitContainerConfigMaps := []string{"configmap-2", "configmap-6"}
	if !equalSlices(envFromInitContainerConfigMaps, expectedEnvFromInitContainerConfigMaps) {
		t.Errorf("Expected initContainer env ConfigMaps %v, got %v", expectedEnvFromInitContainerConfigMaps, envFromInitContainerConfigMaps)
	}
}

func TestProcessNamespaceConfigMapsInitContainerVolumeMountName(t *testing.T) {
	clientset := fake.NewClientset()

	mounted := CreateTestConfigMap(testNamespace, "app-settings", AppLabels)
	orphan := CreateTestConfigMap(testNamespace, "config", AppLabels)

	pod := CreateTestPod(testNamespace, "init-pod", "", []corev1.Volume{
		{
			Name: "config",
			VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{
				LocalObjectReference: corev1.LocalObjectReference{Name: mounted.Name},
			}},
		},
	}, AppLabels)
	pod.Spec.InitContainers = []corev1.Container{
		{
			Name:         "init",
			VolumeMounts: []corev1.VolumeMount{{Name: "config", MountPath: "/etc/app"}},
		},
	}

	if _, err := clientset.CoreV1().Pods(testNamespace).Create(context.TODO(), pod, metav1.CreateOptions{}); err != nil {
		t.Fatalf("Error creating fake Pod: %v", err)
	}
	for _, cm := range []*corev1.ConfigMap{mounted, orphan} {
		if _, err := clientset.CoreV1().ConfigMaps(testNamespace).Create(context.TODO(), cm, metav1.CreateOptions{}); err != nil {
			t.Fatalf("Error creating fake ConfigMap: %v", err)
		}
	}

	unusedConfigMaps, err := processNamespaceConfigMaps(clientset, testNamespace, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused ConfigMaps: %v", err)
	}

	if resourceInfoContains(unusedConfigMaps, mounted.Name) {
		t.Errorf("Expected %s to be used through the Pod volume", mounted.Name)
	}
	if !resourceInfoContains(unusedConfigMaps, orphan.Name) {
		t.Errorf("Expected %s to be reported as unused: it only shares its name with an init container volume mount", orphan.Name)
	}
}

func TestGetUnusedConfigMapsEphemeralContainerEnv(t *testing.T) {
	keyRef := CreateTestConfigMap(testNamespace, "debug-key-ref", AppLabels)
	keyRef.Data = map[string]string{"mode": "verbose"}
	envFrom := CreateTestConfigMap(testNamespace, "debug-env-from", AppLabels)
	envFrom.Data = map[string]string{"DEBUG_LEVEL": "1"}
	orphan := CreateTestConfigMap(testNamespace, "unreferenced", AppLabels)
	pod := CreateTestPod(testNamespace, "debugged-pod", "", nil, AppLabels)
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
	clientset := fake.NewClientset(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: testNamespace}}, pod, keyRef, envFrom, orphan)

	output, err := GetUnusedConfigMaps(&filters.Options{}, clientset, "json", common.Opts{GroupBy: "namespace"})
	if err != nil {
		t.Fatalf("Error retrieving unused ConfigMaps: %v", err)
	}
	var got map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &got); err != nil {
		t.Fatalf("Error unmarshaling unused ConfigMaps: %v", err)
	}
	if unused := got[testNamespace]["ConfigMap"]; !reflect.DeepEqual(unused, []string{orphan.Name}) {
		t.Errorf("Expected only %s to be unused, got %v", orphan.Name, unused)
	}
}

func TestGetUnusedConfigMapsStructured(t *testing.T) {
	clientset := createTestConfigMaps(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedConfigMaps(&filters.Options{}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedConfigmapsStructured: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		testNamespace: {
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
		ObjectMeta: metav1.ObjectMeta{Name: testNamespace},
	}, metav1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testNamespace, err)
	}

	// Create two ConfigMaps - one owned by Deployment, one standalone
	// ConfigMap owned by Deployment
	ownedConfigMap := CreateTestConfigMap(testNamespace, "owned-configmap", AppLabels)
	// Add owner reference to Deployment
	ownedConfigMap.OwnerReferences = []metav1.OwnerReference{
		{
			Kind: "Deployment",
			Name: "test-deployment",
		},
	}

	// Standalone ConfigMap
	standaloneConfigMap := CreateTestConfigMap(testNamespace, "standalone-configmap", AppLabels)

	_, err = clientset.CoreV1().ConfigMaps(testNamespace).Create(context.TODO(), ownedConfigMap, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ConfigMap: %v", err)
	}

	_, err = clientset.CoreV1().ConfigMaps(testNamespace).Create(context.TODO(), standaloneConfigMap, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake ConfigMap: %v", err)
	}

	// Test without filter - should return both
	filterOptsNoSkip := &filters.Options{IgnoreOwnerReferences: false}
	unusedWithoutFilter, err := processNamespaceConfigMaps(clientset, testNamespace, filterOptsNoSkip, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused ConfigMaps: %v", err)
	}

	if len(unusedWithoutFilter) != 2 {
		t.Errorf("Expected 2 unused ConfigMap objects without filter, got %d", len(unusedWithoutFilter))
	}

	// Test with filter - should return only standalone
	filterOptsWithSkip := &filters.Options{IgnoreOwnerReferences: true}
	unusedWithFilter, err := processNamespaceConfigMaps(clientset, testNamespace, filterOptsWithSkip, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused ConfigMaps: %v", err)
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
