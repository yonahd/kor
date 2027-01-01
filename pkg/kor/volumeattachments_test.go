package kor

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sort"
	"testing"

	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	clienttesting "k8s.io/client-go/testing"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

func createTestVolumeAttachments(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	// Create a valid Node
	_, err := clientset.CoreV1().Nodes().Create(context.TODO(), CreateTestNode("node-1"), v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating Node: %v", err)
	}

	// Create a valid PV
	_, err = clientset.CoreV1().PersistentVolumes().Create(context.TODO(), CreateTestPV("pv-1", "", map[string]string{}, ""), v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating PV: %v", err)
	}

	// Create a valid CSIDriver
	_, err = clientset.StorageV1().CSIDrivers().Create(context.TODO(), CreateTestCSIDriver("csi-driver-1"), v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating CSIDriver: %v", err)
	}

	// Create VolumeAttachments
	_, err = clientset.StorageV1().VolumeAttachments().Create(context.TODO(), CreateTestVolumeAttachment("va-1", "csi-driver-1", "node-1", "pv-1"), v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating VolumeAttachment %s: %v", "va-1", err)
	}

	_, err = clientset.StorageV1().VolumeAttachments().Create(context.TODO(), CreateTestVolumeAttachment("va-2", "csi-driver-1", "node-1", "pv-unknown"), v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating VolumeAttachment %s: %v", "va-2", err)
	}

	_, err = clientset.StorageV1().VolumeAttachments().Create(context.TODO(), CreateTestVolumeAttachment("va-3", "csi-driver-1", "node-unknown", "pv-1"), v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating VolumeAttachment %s: %v", "va-3", err)
	}

	_, err = clientset.StorageV1().VolumeAttachments().Create(context.TODO(), CreateTestVolumeAttachment("va-4", "csi-driver-unknown", "node-1", "pv-1"), v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating VolumeAttachment %s: %v", "va-4", err)
	}

	return clientset
}

func TestGetUnusedVolumeAttachments(t *testing.T) {
	clientset := createTestVolumeAttachments(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedVolumeAttachments(&filters.Options{}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedVolumeAttachments: %v", err)
	}

	// Expected unused resources:
	// - va-2: No PV
	// - va-3: No Node
	// - va-4: No Driver
	expectedUnused := []string{"va-2", "va-3", "va-4"}
	expectedOutput := map[string]map[string][]string{
		"": {
			"VolumeAttachment": expectedUnused,
		},
	}

	var actualOutput map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actualOutput); err != nil {
		t.Fatalf("Error unmarshaling actual output: %v", err)
	}

	// Sort before comparing since order is not guaranteed
	sort.Strings(expectedOutput[""]["VolumeAttachment"])
	sort.Strings(actualOutput[""]["VolumeAttachment"])

	if !reflect.DeepEqual(expectedOutput, actualOutput) {
		t.Errorf("Expected output %+v, but got %+v", expectedOutput, actualOutput)
	}
}

func TestProcessVolumeAttachmentsLookupError(t *testing.T) {
	forbidden := func(resource string) error {
		return apierrors.NewForbidden(corev1.Resource(resource), "", errors.New("not allowed"))
	}

	tests := []struct {
		name       string
		resource   string
		err        error
		wantUnused []string
	}{
		{name: "PersistentVolumes forbidden", resource: "persistentvolumes", err: forbidden("persistentvolumes"), wantUnused: []string{"va-3", "va-4"}},
		{name: "Nodes forbidden", resource: "nodes", err: forbidden("nodes"), wantUnused: []string{"va-2", "va-4"}},
		{name: "csidrivers forbidden", resource: "csidrivers", err: apierrors.NewForbidden(storagev1.Resource("csidrivers"), "", errors.New("not allowed")), wantUnused: []string{"va-2", "va-3"}},
		{name: "Nodes server error", resource: "nodes", err: apierrors.NewInternalError(errors.New("etcd timeout")), wantUnused: []string{"va-2", "va-4"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clientset := createTestVolumeAttachments(t)
			clientset.PrependReactor("get", tt.resource, func(clienttesting.Action) (bool, runtime.Object, error) {
				return true, nil, tt.err
			})

			unused, err := processVolumeAttachments(clientset, &filters.Options{})
			if err != nil {
				t.Fatalf("Error retrieving unused VolumeAttachments: %v", err)
			}

			var names []string
			for _, va := range unused {
				names = append(names, va.Name)
			}
			sort.Strings(names)
			if !reflect.DeepEqual(names, tt.wantUnused) {
				t.Errorf("Expected unused VolumeAttachments %v, got %v", tt.wantUnused, names)
			}
		})
	}
}

func TestProcessVolumeAttachmentsInUse(t *testing.T) {
	inline := CreateTestVolumeAttachment("va", "csi-driver-1", "node-1", "")
	inline.Spec.Source = storagev1.VolumeAttachmentSource{InlineVolumeSpec: &corev1.PersistentVolumeSpec{}}
	inlineWithoutNode := inline.DeepCopy()
	inlineWithoutNode.Spec.NodeName = "node-unknown"
	withoutCSIDriver := CreateTestVolumeAttachment("va", "csi-driver-2", "node-1", "pv-1")
	csiNode := func(drivers ...string) *storagev1.CSINode {
		node := &storagev1.CSINode{ObjectMeta: v1.ObjectMeta{Name: "node-1"}}
		for _, driver := range drivers {
			node.Spec.Drivers = append(node.Spec.Drivers, storagev1.CSINodeDriver{Name: driver, NodeID: "node-1"})
		}
		return node
	}

	tests := []struct {
		name       string
		va         *storagev1.VolumeAttachment
		csiNode    *storagev1.CSINode
		csiNodeErr error
		wantReason string
	}{
		{name: "volume defined in the Pod", va: inline, csiNode: csiNode()},
		{name: "volume defined in the Pod, Node gone", va: inlineWithoutNode, csiNode: csiNode(), wantReason: "Node node-unknown does not exist"},
		{name: "no CSIDriver, driver on the Node", va: withoutCSIDriver, csiNode: csiNode("csi-driver-1", "csi-driver-2")},
		{name: "no CSIDriver, driver not on the Node", va: withoutCSIDriver, csiNode: csiNode("csi-driver-1"), wantReason: "CSIDriver csi-driver-2 does not exist"},
		{name: "no CSIDriver, csinodes forbidden", va: withoutCSIDriver, csiNode: csiNode(), csiNodeErr: apierrors.NewForbidden(storagev1.Resource("csinodes"), "", errors.New("not allowed"))},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clientset := fake.NewClientset(CreateTestNode("node-1"), CreateTestPV("pv-1", "", nil, ""), CreateTestCSIDriver("csi-driver-1"), tt.va, tt.csiNode)
			if tt.csiNodeErr != nil {
				clientset.PrependReactor("get", "csinodes", func(clienttesting.Action) (bool, runtime.Object, error) {
					return true, nil, tt.csiNodeErr
				})
			}

			unused, err := processVolumeAttachments(clientset, &filters.Options{})
			if err != nil {
				t.Fatalf("Error retrieving unused VolumeAttachments: %v", err)
			}

			var want []ResourceInfo
			if tt.wantReason != "" {
				want = []ResourceInfo{{Name: "va", Reason: tt.wantReason}}
			}
			if !reflect.DeepEqual(unused, want) {
				t.Errorf("Expected unused VolumeAttachments %v, got %v", want, unused)
			}
		})
	}
}

func TestFilterOwnerReferencedVolumeAttachments(t *testing.T) {
	clientset := fake.NewClientset()

	// Create a valid Node
	_, err := clientset.CoreV1().Nodes().Create(context.TODO(), CreateTestNode("node-1"), v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating Node: %v", err)
	}

	// Create a valid PV
	_, err = clientset.CoreV1().PersistentVolumes().Create(context.TODO(), CreateTestPV("pv-1", "", map[string]string{}, ""), v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating PV: %v", err)
	}

	// Create a valid CSIDriver
	_, err = clientset.StorageV1().CSIDrivers().Create(context.TODO(), CreateTestCSIDriver("csi-driver-1"), v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating CSIDriver: %v", err)
	}

	// Create two VolumeAttachments - one owned by another resource, one standalone
	// VolumeAttachment owned by another resource (with invalid PV to make it unused)
	ownedVA := CreateTestVolumeAttachment("owned-va", "csi-driver-1", "node-1", "invalid-pv")
	// Add owner reference to another resource
	ownedVA.OwnerReferences = []v1.OwnerReference{
		{
			Kind: "Pod",
			Name: "test-pod",
		},
	}

	// Standalone VolumeAttachment (with invalid PV to make it unused)
	standaloneVA := CreateTestVolumeAttachment("standalone-va", "csi-driver-1", "node-1", "invalid-pv")

	_, err = clientset.StorageV1().VolumeAttachments().Create(context.TODO(), ownedVA, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake VolumeAttachment: %v", err)
	}

	_, err = clientset.StorageV1().VolumeAttachments().Create(context.TODO(), standaloneVA, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake VolumeAttachment: %v", err)
	}

	// Test without filter - should return both
	filterOptsNoSkip := &filters.Options{IgnoreOwnerReferences: false}
	unusedWithoutFilter, err := processVolumeAttachments(clientset, filterOptsNoSkip)
	if err != nil {
		t.Fatalf("Error retrieving unused VolumeAttachments: %v", err)
	}

	if len(unusedWithoutFilter) != 2 {
		t.Errorf("Expected 2 unused VolumeAttachment objects without filter, got %d", len(unusedWithoutFilter))
	}

	// Test with filter - should return only standalone
	filterOptsWithSkip := &filters.Options{IgnoreOwnerReferences: true}
	unusedWithFilter, err := processVolumeAttachments(clientset, filterOptsWithSkip)
	if err != nil {
		t.Fatalf("Error retrieving unused VolumeAttachments: %v", err)
	}

	if len(unusedWithFilter) != 1 {
		t.Errorf("Expected 1 unused VolumeAttachment object with filter, got %d", len(unusedWithFilter))
	}

	if unusedWithFilter[0].Name != "standalone-va" {
		t.Errorf("Expected standalone-va to be unused, got %s", unusedWithFilter[0].Name)
	}
}
