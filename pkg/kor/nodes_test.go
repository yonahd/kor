package kor

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	clienttesting "k8s.io/client-go/testing"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

func createTestReadyNode(name string) *corev1.Node {
	node := CreateTestNode(name)
	node.CreationTimestamp = metav1.NewTime(time.Now().Add(-24 * time.Hour))
	node.Status.Conditions = []corev1.NodeCondition{{Type: corev1.NodeReady, Status: corev1.ConditionTrue}}
	return node
}

func TestProcessNodes(t *testing.T) {
	workload := CreateTestPod(testNamespace, "workload", "", nil, nil)
	workload.Spec.NodeName = "test-node"
	workload.Status.Phase = corev1.PodRunning

	daemon := workload.DeepCopy()
	daemon.Name = "daemon"
	daemon.OwnerReferences = []metav1.OwnerReference{{Kind: "DaemonSet", APIVersion: "apps/v1"}}
	customDaemon := daemon.DeepCopy()
	customDaemon.OwnerReferences[0].APIVersion = "example.com/v1"
	mirror := workload.DeepCopy()
	mirror.Name = "mirror"
	mirror.Annotations = map[string]string{corev1.MirrorPodAnnotationKey: "hash"}
	succeeded := workload.DeepCopy()
	succeeded.Name = "succeeded"
	succeeded.Status.Phase = corev1.PodSucceeded
	failed := workload.DeepCopy()
	failed.Name = "failed"
	failed.Status.Phase = corev1.PodFailed
	unbound := workload.DeepCopy()
	unbound.Spec.NodeName = ""
	pending := workload.DeepCopy()
	pending.Status.Phase = corev1.PodPending
	terminating := workload.DeepCopy()
	terminating.DeletionTimestamp = &metav1.Time{Time: time.Now()}
	excluded := workload.DeepCopy()
	excluded.Namespace = "excluded"

	const longDuration = 3*time.Hour + 20*time.Minute
	const readyReason = "No workload pods"
	const notReadyReason = "NotReady for 3h20m, no workload pods"

	tests := []struct {
		name     string
		status   corev1.ConditionStatus
		age      time.Duration
		pods     []runtime.Object
		labels   map[string]string
		cordoned bool
		filters  filters.Options
		reason   string
	}{
		{name: "Ready without pods", status: corev1.ConditionTrue, reason: readyReason},
		{name: "Ready with DaemonSet and mirror pods", status: corev1.ConditionTrue, pods: []runtime.Object{daemon, mirror}, reason: readyReason},
		{name: "Ready with terminal pods", status: corev1.ConditionTrue, pods: []runtime.Object{succeeded, failed}, reason: readyReason},
		{name: "Ready with unbound pod", status: corev1.ConditionTrue, pods: []runtime.Object{unbound}, reason: readyReason},
		{name: "NotReady past threshold", status: corev1.ConditionFalse, age: longDuration, reason: notReadyReason},
		{name: "NotReady within threshold", status: corev1.ConditionFalse, age: time.Minute},
		{name: "Unknown past threshold", status: corev1.ConditionUnknown, age: longDuration, reason: notReadyReason},
		{name: "Unknown within threshold", status: corev1.ConditionUnknown, age: time.Minute},
		{name: "No Ready condition past threshold", age: longDuration, reason: notReadyReason},
		{name: "No Ready condition within threshold", age: time.Minute},
		{name: "Ready with workload", status: corev1.ConditionTrue, pods: []runtime.Object{workload}},
		{name: "Ready with pod of a custom DaemonSet kind", status: corev1.ConditionTrue, pods: []runtime.Object{customDaemon}},
		{name: "Ready with bound Pending pod", status: corev1.ConditionTrue, pods: []runtime.Object{pending}},
		{name: "NotReady with Terminating workload", status: corev1.ConditionFalse, age: longDuration, pods: []runtime.Object{terminating}},
		{name: "Unknown with workload", status: corev1.ConditionUnknown, age: longDuration, pods: []runtime.Object{workload}},
		{name: "Workload in excluded namespace", status: corev1.ConditionTrue, pods: []runtime.Object{excluded}, filters: filters.Options{ExcludeNamespaces: []string{"excluded"}}},
		{name: "Workload outside included namespace", status: corev1.ConditionTrue, pods: []runtime.Object{excluded}, filters: filters.Options{IncludeNamespaces: []string{testNamespace}}},
		{name: "Control plane", status: corev1.ConditionTrue, labels: map[string]string{"node-role.kubernetes.io/control-plane": ""}},
		{name: "Legacy master", status: corev1.ConditionTrue, labels: map[string]string{"node-role.kubernetes.io/master": ""}},
		{name: "Dedicated etcd", status: corev1.ConditionTrue, labels: map[string]string{"node-role.kubernetes.io/etcd": ""}},
		{name: "RKE1 control plane", status: corev1.ConditionTrue, labels: map[string]string{"node-role.kubernetes.io/controlplane": ""}},
		{name: "Cordoned", status: corev1.ConditionTrue, cordoned: true, reason: readyReason + " (cordoned)"},
		{name: "Marked used", status: corev1.ConditionTrue, labels: UsedLabels},
		{
			name: "Marked unused on control plane with workload",
			pods: []runtime.Object{workload}, age: time.Minute,
			labels: map[string]string{"kor/used": "false", "node-role.kubernetes.io/control-plane": ""},
			reason: "Marked with unused label",
		},
		{name: "Include label mismatch", status: corev1.ConditionTrue, filters: filters.Options{IncludeLabels: "team=ops"}},
		{name: "Exclude label match", status: corev1.ConditionTrue, labels: map[string]string{"team": "ops"}, filters: filters.Options{ExcludeLabels: []string{"team=ops"}}},
		{name: "Marked unused but filtered out by the user", labels: UnusedLabels, status: corev1.ConditionTrue, filters: filters.Options{IncludeLabels: "team=ops"}},
		{name: "Node age filter", status: corev1.ConditionTrue, filters: filters.Options{OlderThan: "48h"}},
		{name: "Ignore owner references", status: corev1.ConditionTrue, filters: filters.Options{IgnoreOwnerReferences: true}},
	}

	for i := range tests {
		tt := &tests[i]
		t.Run(tt.name, func(t *testing.T) {
			node := createTestReadyNode("test-node")
			node.Labels = tt.labels
			node.Spec.Unschedulable = tt.cordoned
			if tt.filters.IgnoreOwnerReferences {
				node.OwnerReferences = []metav1.OwnerReference{{Kind: "Machine", Name: "test-machine"}}
			}
			transition := metav1.NewTime(time.Now().Add(-tt.age))
			if tt.status == "" {
				node.CreationTimestamp = transition
				node.Status.Conditions = nil
			} else {
				node.Status.Conditions[0].Status = tt.status
				node.Status.Conditions[0].LastTransitionTime = transition
			}
			clientset := fake.NewClientset(append([]runtime.Object{node}, tt.pods...)...)
			got, err := processNodes(clientset, &tt.filters, common.Opts{NotReadyThreshold: 15 * time.Minute})
			if err != nil {
				t.Fatal(err)
			}
			var want []ResourceInfo
			if tt.reason != "" {
				want = []ResourceInfo{{Name: node.Name, Reason: tt.reason}}
			}
			if !slices.Equal(got, want) {
				t.Errorf("Expected unused nodes %v, got %v", want, got)
			}
		})
	}
}

func TestNodeReadinessThresholdBoundary(t *testing.T) {
	now := time.Now()
	threshold := 15 * time.Minute
	node := createTestReadyNode("test-node")
	node.Status.Conditions[0].Status = corev1.ConditionFalse
	node.Status.Conditions[0].LastTransitionTime = metav1.NewTime(now.Add(-threshold))
	if reason := nodeReadinessReason(*node, now, threshold); reason != "" {
		t.Errorf("Expected no reason at the threshold, got %q", reason)
	}
	if reason := nodeReadinessReason(*node, now.Add(time.Nanosecond), threshold); reason != "NotReady for 15m, no workload pods" {
		t.Errorf("Expected NotReady reason after the threshold, got %q", reason)
	}
}

func TestNodeReadinessWithoutTransitionTime(t *testing.T) {
	node := createTestReadyNode("test-node")
	for _, status := range []corev1.ConditionStatus{corev1.ConditionFalse, corev1.ConditionUnknown} {
		node.Status.Conditions[0].Status = status
		if reason := nodeReadinessReason(*node, time.Now(), 15*time.Minute); reason != "" {
			t.Errorf("Expected no reason for Ready=%s without a transition time, got %q", status, reason)
		}
	}
}

func TestProcessNodesOnlyWorkloadNodeIsOccupied(t *testing.T) {
	pod := CreateTestPod(testNamespace, "workload", "", nil, nil)
	pod.Spec.NodeName = "busy-node"
	clientset := fake.NewClientset(createTestReadyNode("busy-node"), createTestReadyNode("idle-node"), pod)

	got, err := processNodes(clientset, &filters.Options{}, common.Opts{})
	if err != nil {
		t.Fatal(err)
	}
	if want := []ResourceInfo{{Name: "idle-node", Reason: "No workload pods"}}; !slices.Equal(got, want) {
		t.Errorf("Expected %v, got %v", want, got)
	}
}

func TestGetUnusedNodesThreshold(t *testing.T) {
	node := createTestReadyNode("test-node")
	node.Status.Conditions[0].Status = corev1.ConditionFalse
	node.Status.Conditions[0].LastTransitionTime = metav1.NewTime(time.Now().Add(-time.Hour))
	clientset := fake.NewClientset(node)

	for threshold, reported := range map[time.Duration]bool{30 * time.Minute: true, 2 * time.Hour: false} {
		output, err := GetUnusedNodes(&filters.Options{}, clientset, "json", common.Opts{GroupBy: "namespace", NotReadyThreshold: threshold})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(output, node.Name) != reported {
			t.Errorf("Expected reported=%t with a threshold of %s, got %s", reported, threshold, output)
		}
	}
}

func TestGetUnusedMultiNodeAliases(t *testing.T) {
	originalKinds := ResourceKindList
	t.Cleanup(func() { ResourceKindList = originalKinds })
	ResourceKindList = map[string]ResourceKind{
		"node":  {Plural: "nodes", ShortNames: []string{"no"}},
		"nodes": {Plural: "nodes"}, // metrics.k8s.io, no singular name
	}
	clientset := fake.NewClientset(createTestReadyNode("test-node"))

	output, err := GetUnusedMulti("nodes,node,no", &filters.Options{}, clientset, nil, nil, "json", common.Opts{GroupBy: "resource"})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &got); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got["Node"][""], []string{"test-node"}) {
		t.Errorf("Expected test-node once, got %s", output)
	}
	podLists := 0
	for _, action := range clientset.Actions() {
		if action.Matches("list", "pods") {
			podLists++
		}
	}
	if podLists != 1 {
		t.Errorf("Expected one pod list, got %d", podLists)
	}
}

func TestGetUnusedNodesPodListError(t *testing.T) {
	clientset := fake.NewClientset(createTestReadyNode("test-node"), &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: "forced-node", Labels: UnusedLabels},
	})
	listErr := errors.New("pod list failed")
	clientset.PrependReactor("list", "pods", func(clienttesting.Action) (bool, runtime.Object, error) {
		return true, nil, listErr
	})

	output, err := GetUnusedNodes(&filters.Options{}, clientset, "json", common.Opts{GroupBy: "namespace"})
	if !errors.Is(err, listErr) || output != "" {
		t.Errorf("Expected no output and pod list error, got %q, %v", output, err)
	}
	actions := clientset.Actions()
	if len(actions) != 2 || !actions[0].Matches("list", "nodes") ||
		!actions[1].Matches("list", "pods") || actions[1].GetNamespace() != metav1.NamespaceAll {
		t.Errorf("Expected a node list followed by one cluster-wide pod list, got %v", actions)
	}
}

func TestGetUnusedNodesDelete(t *testing.T) {
	node := createTestReadyNode("test-node")
	node.DeletionTimestamp = &metav1.Time{Time: time.Now()}
	node.Finalizers = []string{"example.com/finalizer"}
	clientset := fake.NewClientset(node)

	stderr, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stderr.Close() })
	originalStderr := os.Stderr
	os.Stderr = stderr
	t.Cleanup(func() { os.Stderr = originalStderr })

	opts := common.Opts{GroupBy: "namespace", ShowReason: true, DeleteFlag: true, NoInteractive: true}
	output, err := GetUnusedNodes(&filters.Options{}, clientset, "json", opts)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]map[string][]ResourceInfo
	if err := json.Unmarshal([]byte(output), &got); err != nil {
		t.Fatal(err)
	}
	want := []ResourceInfo{{Name: node.Name, Reason: "No workload pods"}}
	if !slices.Equal(got[""]["Node"], want) {
		t.Errorf("Expected %v in output, got %s", want, output)
	}
	message, err := os.ReadFile(stderr.Name())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(message), "Deleting Node is not supported, leaving the entries as reported") {
		t.Errorf("Expected a report-only message on stderr, got %q", message)
	}
	remaining, err := clientset.CoreV1().Nodes().Get(context.Background(), node.Name, metav1.GetOptions{})
	if err != nil || !slices.Equal(remaining.Finalizers, node.Finalizers) {
		t.Errorf("Expected node with finalizers to remain, got %v, %v", remaining, err)
	}
}
