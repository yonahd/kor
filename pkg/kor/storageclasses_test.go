package kor

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/kubernetes/fake"
	clienttesting "k8s.io/client-go/testing"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

func createTestStorageClass(t *testing.T) *fake.Clientset {
	clientset := fake.NewClientset()

	sc1 := CreateTestStorageClass("test-sc1", "kor.com")
	_, err := clientset.StorageV1().StorageClasses().Create(context.TODO(), sc1, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake %s: %v", "StorageClass", err)
	}

	return clientset
}

func TestRetrieveUsedStorageClassesFromPVCs(t *testing.T) {
	clientset := createTestPVCs(t)
	usedStorageClasses, err := retrieveUsedStorageClasses(context.Background(), clientset)

	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	if !contains(usedStorageClasses, "test-sc1") {
		t.Errorf("Expected 'test-sc1', got %v", usedStorageClasses)
	}
}

func TestRetrieveUsedStorageClassesFromPVs(t *testing.T) {
	clientset := createTestPVs(t)
	usedStorageClasses, err := retrieveUsedStorageClasses(context.Background(), clientset)

	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	if !contains(usedStorageClasses, "test-sc1") {
		t.Errorf("Expected 'test-sc1', got %v", usedStorageClasses)
	}
}

func TestProcessStorageClasses(t *testing.T) {
	clientset := createTestStorageClass(t)
	unusedStorageClasses, err := processStorageClasses(clientset, &filters.Options{})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}

	if len(unusedStorageClasses) != 1 {
		t.Errorf("Expected 1 used StorageClasses, got %d", len(unusedStorageClasses))
	}

	if unusedStorageClasses[0].Name != "test-sc1" {
		t.Errorf("Expected 'test-sc1', got %s", unusedStorageClasses[0])
	}
}

func TestProcessStorageClassesClaimTemplates(t *testing.T) {
	statefulClass, ephemeralClass := "stateful-sc", "ephemeral-sc"
	statefulSet := createTestStatefulSetWithClaims("database", "db", 0, "data")
	statefulSet.Spec.VolumeClaimTemplates[0].Spec.StorageClassName = &statefulClass
	volume := CreateEphemeralVolumeDefinition("scratch", "1Gi")
	volume.Ephemeral.VolumeClaimTemplate.Spec.StorageClassName = &ephemeralClass
	cronJob := CreateTestCronJob("backup", "backup", corev1.PodSpec{Volumes: []corev1.Volume{*volume}})

	tests := []struct {
		name       string
		forbidden  schema.GroupResource
		wantUnused []string
	}{
		{name: "all lists allowed", wantUnused: []string{"unused-sc"}},
		{"StatefulSets forbidden", appsv1.Resource("statefulsets"), []string{statefulClass, "unused-sc"}},
		{"CronJobs forbidden", batchv1.Resource("cronjobs"), []string{ephemeralClass, "unused-sc"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clientset := fake.NewClientset(statefulSet, cronJob,
				CreateTestStorageClass(statefulClass, "kor.com"),
				CreateTestStorageClass(ephemeralClass, "kor.com"),
				CreateTestStorageClass("unused-sc", "kor.com"),
			)
			if tt.forbidden.Resource != "" {
				clientset.PrependReactor("list", tt.forbidden.Resource, func(clienttesting.Action) (bool, runtime.Object, error) {
					return true, nil, apierrors.NewForbidden(tt.forbidden, "", nil)
				})
			}

			unused, err := processStorageClasses(clientset, &filters.Options{})
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, class := range unused {
				got = append(got, class.Name)
			}
			slices.Sort(got)
			if !slices.Equal(got, tt.wantUnused) {
				t.Errorf("Expected unused StorageClasses %v, got %v", tt.wantUnused, got)
			}
		})
	}
}

func TestRetrieveUsedStorageClassesListErrors(t *testing.T) {
	for _, resource := range []string{"statefulsets", "cronjobs"} {
		t.Run(resource, func(t *testing.T) {
			clientset := fake.NewClientset()
			clientset.PrependReactor("list", resource, func(clienttesting.Action) (bool, runtime.Object, error) {
				return true, nil, apierrors.NewInternalError(context.DeadlineExceeded)
			})
			_, err := retrieveUsedStorageClasses(context.Background(), clientset)
			if !apierrors.IsInternalError(err) {
				t.Errorf("Expected internal error from listing %s, got %v", resource, err)
			}
		})
	}
}

func TestGetUnusedStorageClassesStructured(t *testing.T) {
	clientset := createTestStorageClass(t)

	opts := common.Opts{
		WebhookURL:    "",
		Channel:       "",
		Token:         "",
		DeleteFlag:    false,
		NoInteractive: true,
		GroupBy:       "namespace",
	}

	output, err := GetUnusedStorageClasses(&filters.Options{}, clientset, "json", opts)
	if err != nil {
		t.Fatalf("Error calling GetUnusedStorageClasses: %v", err)
	}

	expectedOutput := map[string]map[string][]string{
		"": {
			"StorageClass": {"test-sc1"},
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

func TestFilterOwnerReferencedStorageClasses(t *testing.T) {
	clientset := fake.NewClientset()

	// Create two StorageClasses - one owned by another resource, one standalone
	// StorageClass owned by another resource
	ownedSC := CreateTestStorageClass("owned-sc", "kor.com")
	// Add owner reference to another resource
	ownedSC.OwnerReferences = []v1.OwnerReference{
		{
			Kind: "Application",
			Name: "test-application",
		},
	}

	// Standalone StorageClass
	standaloneSC := CreateTestStorageClass("standalone-sc", "kor.com")

	_, err := clientset.StorageV1().StorageClasses().Create(context.TODO(), ownedSC, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake StorageClass: %v", err)
	}

	_, err = clientset.StorageV1().StorageClasses().Create(context.TODO(), standaloneSC, v1.CreateOptions{})
	if err != nil {
		t.Fatalf("Error creating fake StorageClass: %v", err)
	}

	// Test without filter - should return both
	filterOptsNoSkip := &filters.Options{IgnoreOwnerReferences: false}
	unusedWithoutFilter, err := processStorageClasses(clientset, filterOptsNoSkip)
	if err != nil {
		t.Fatalf("Error retrieving unused StorageClasses: %v", err)
	}

	if len(unusedWithoutFilter) != 2 {
		t.Errorf("Expected 2 unused StorageClass objects without filter, got %d", len(unusedWithoutFilter))
	}

	// Test with filter - should return only standalone
	filterOptsWithSkip := &filters.Options{IgnoreOwnerReferences: true}
	unusedWithFilter, err := processStorageClasses(clientset, filterOptsWithSkip)
	if err != nil {
		t.Fatalf("Error retrieving unused StorageClasses: %v", err)
	}

	if len(unusedWithFilter) != 1 {
		t.Errorf("Expected 1 unused StorageClass object with filter, got %d", len(unusedWithFilter))
	}

	if unusedWithFilter[0].Name != "standalone-sc" {
		t.Errorf("Expected standalone-sc to be unused, got %s", unusedWithFilter[0].Name)
	}
}

func TestSkipDefaultStorageClasses(t *testing.T) {
	clientset := fake.NewClientset()

	classes := []struct {
		name        string
		annotations map[string]string
	}{
		{
			name:        "default-sc",
			annotations: map[string]string{"storageclass.kubernetes.io/is-default-class": "true"},
		},
		{
			name:        "beta-default-sc",
			annotations: map[string]string{"storageclass.beta.kubernetes.io/is-default-class": "true"},
		},
		{
			name:        "non-default-sc",
			annotations: map[string]string{"storageclass.kubernetes.io/is-default-class": "false"},
		},
		{
			name: "regular-sc",
		},
	}

	for _, tc := range classes {
		sc := CreateTestStorageClass(tc.name, "kor.com")
		sc.Annotations = tc.annotations
		if _, err := clientset.StorageV1().StorageClasses().Create(context.TODO(), sc, v1.CreateOptions{}); err != nil {
			t.Fatalf("Error creating fake StorageClass %s: %v", tc.name, err)
		}
	}

	unusedStorageClasses, err := processStorageClasses(clientset, &filters.Options{})
	if err != nil {
		t.Fatalf("Error processing StorageClasses: %v", err)
	}

	got := make([]string, len(unusedStorageClasses))
	for i, sc := range unusedStorageClasses {
		got[i] = sc.Name
	}
	slices.Sort(got)

	want := []string{"non-default-sc", "regular-sc"}
	if !slices.Equal(got, want) {
		t.Errorf("Expected unused StorageClasses %v, got %v", want, got)
	}
}
