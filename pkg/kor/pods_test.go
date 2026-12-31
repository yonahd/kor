package kor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	fake "k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

func createTestPods(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testNamespace, err)
	}

	pod1 := CreateTestPod(testNamespace, "pod-1", "", nil, AppLabels)
	pod1.Status = corev1.PodStatus{
		Phase:   corev1.PodRunning,
		Reason:  "",
		Message: "",
	}
	pod2 := CreateTestPod(testNamespace, "pod-2", "", nil, AppLabels)
	pod2.Status = corev1.PodStatus{
		Phase:   corev1.PodFailed,
		Reason:  "Evicted",
		Message: "",
	}

	crashLooping := []corev1.ContainerStatus{{
		State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}},
	}}
	pod3 := CreateTestPod(testNamespace, "pod-3", "", nil, AppLabels)
	pod3.Status = corev1.PodStatus{
		Phase:             corev1.PodRunning,
		ContainerStatuses: crashLooping,
	}

	pod4 := CreateTestPod(testNamespace, "pod-4", "", nil, AppLabels)
	pod4.Status = corev1.PodStatus{
		Phase:   corev1.PodSucceeded,
		Reason:  "",
		Message: "",
	}

	pod5 := CreateTestPod(testNamespace, "pod-5", "", nil, AppLabels)
	pod5.Labels = map[string]string{"kor/used": "true"}
	pod5.Status = corev1.PodStatus{
		Phase:   corev1.PodFailed,
		Reason:  "Evicted",
		Message: "",
	}

	pod6 := CreateTestPod(testNamespace, "pod-6", "", nil, AppLabels)
	pod6.Labels = map[string]string{"kor/used": "false"}
	pod6.Status = corev1.PodStatus{
		Phase:   corev1.PodFailed,
		Reason:  "Evicted",
		Message: "",
	}

	pod7 := CreateTestPod(testNamespace, "pod-7", "", nil, AppLabels)
	pod7.Status = corev1.PodStatus{
		Phase:                 corev1.PodPending,
		InitContainerStatuses: crashLooping,
	}

	pods := []*corev1.Pod{
		pod1,
		pod2,
		pod3,
		pod4,
		pod5,
		pod6,
		pod7,
	}

	// Add test Pods to the clientset
	for _, pod := range pods {
		_, err = clientset.CoreV1().Pods(pod.Namespace).Create(context.TODO(), pod, v1.CreateOptions{})
		if err != nil {
			t.Fatalf("Error creating fake Pod: %v", err)
		}
	}

	return clientset
}

func TestProcessNamespacePods(t *testing.T) {
	clientset := createTestPods(t)
	evictedPods, err := processNamespacePods(clientset, testNamespace, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Errorf("Unexpected error: %v", err)
	}

	expectedEvictedPods := []string{
		"pod-2",
		"pod-3",
		"pod-6",
		"pod-7",
	}

	if len(evictedPods) != len(expectedEvictedPods) {
		t.Errorf("Expected %d evicted Pods, got %d", len(expectedEvictedPods), len(evictedPods))
	}

	for i, pod := range evictedPods {
		if pod.Name != expectedEvictedPods[i] {
			t.Errorf("Expected evicted Pod %s, got %s", expectedEvictedPods[i], pod)
		}
	}
}

func TestGetUnusedPodsStructured(t *testing.T) {
	clientset := createTestPods(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedPods(&filters.Options{}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedPodsStructured: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		testNamespace: {
			"Pod": {
				"pod-2",
				"pod-3",
				"pod-6",
				"pod-7",
			},
		},
	}

	var actualOutput map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actualOutput); err != nil {
		t.Fatalf("Error unmarshaling actual output: %v", err)
	}

	if !reflect.DeepEqual(expectedOutput, actualOutput) {
		t.Errorf("Expected output does not match actual output")
		t.Errorf("Expected: %v", expectedOutput)
		t.Errorf("Actual: %v", actualOutput)
	}
}

func TestFilterOwnerReferencedPods(t *testing.T) {
	clientset := fake.NewClientset()

	_, err := clientset.CoreV1().Namespaces().Create(context.TODO(), &corev1.Namespace{
		ObjectMeta: v1.ObjectMeta{Name: testNamespace},
	}, v1.CreateOptions{})

	if err != nil {
		t.Fatalf("Error creating namespace %s: %v", testNamespace, err)
	}

	// Create two Pods - one owned by Deployment, one standalone
	// Pod owned by Deployment (failed)
	ownedPod := CreateTestPod(testNamespace, "owned-pod", "", nil, AppLabels)
	ownedPod.Status = corev1.PodStatus{
		Phase:   corev1.PodFailed,
		Reason:  "Evicted",
		Message: "",
	}
	// Add owner reference to Deployment
	ownedPod.OwnerReferences = []v1.OwnerReference{
		{
			Kind: "ReplicaSet",
			Name: "test-replicaset",
		},
	}

	// Standalone Pod (failed)
	standalonePod := CreateTestPod(testNamespace, "standalone-pod", "", nil, AppLabels)
	standalonePod.Status = corev1.PodStatus{
		Phase:   corev1.PodFailed,
		Reason:  "Evicted",
		Message: "",
	}

	_, err = clientset.CoreV1().Pods(testNamespace).Create(context.TODO(), ownedPod, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake Pod: %v", err)
	}

	_, err = clientset.CoreV1().Pods(testNamespace).Create(context.TODO(), standalonePod, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake Pod: %v", err)
	}

	// Test without filter - should return both
	filterOptsNoSkip := &filters.Options{IgnoreOwnerReferences: false}
	unusedWithoutFilter, err := processNamespacePods(clientset, testNamespace, filterOptsNoSkip, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused Pods: %v", err)
	}

	if len(unusedWithoutFilter) != 2 {
		t.Errorf("Expected 2 unused Pod objects without filter, got %d", len(unusedWithoutFilter))
	}

	// Test with filter - should return only standalone
	filterOptsWithSkip := &filters.Options{IgnoreOwnerReferences: true}
	unusedWithFilter, err := processNamespacePods(clientset, testNamespace, filterOptsWithSkip, common.Opts{})
	if err != nil {
		t.Fatalf("Error retrieving unused Pods: %v", err)
	}

	if len(unusedWithFilter) != 1 {
		t.Errorf("Expected 1 unused Pod object with filter, got %d", len(unusedWithFilter))
	}

	if unusedWithFilter[0].Name != "standalone-pod" {
		t.Errorf("Expected standalone-pod to be unused, got %s", unusedWithFilter[0].Name)
	}
}

func init() {
	scheme.Scheme = runtime.NewScheme()
	_ = corev1.AddToScheme(scheme.Scheme)
}

func TestProcessNamespacePodsPropagatesCancellation(t *testing.T) {
	requestStarted := make(chan struct{})
	requestCanceled := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(requestStarted)
		<-r.Context().Done()
		close(requestCanceled)
	}))
	defer server.Close()

	clientset, err := kubernetes.NewForConfig(&rest.Config{Host: server.URL})
	if err != nil {
		t.Fatalf("failed to create clientset: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := processNamespacePods(clientset, testNamespace, &filters.Options{Context: ctx}, common.Opts{})
		done <- err
	}()

	select {
	case <-requestStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("Pod list request did not start")
	}
	cancel()

	select {
	case <-requestCanceled:
	case <-time.After(2 * time.Second):
		t.Fatal("Pod list request did not receive cancellation")
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected canceled Pod list to return an error")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Pod listing did not return after cancellation")
	}
}
