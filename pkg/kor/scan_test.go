package kor

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

func createScanTestConfigmap(name string, labels map[string]string, owned, pendingDeletion bool) corev1.ConfigMap {
	configmap := CreateTestConfigmap(testNamespace, name, labels)
	if owned {
		configmap.OwnerReferences = []metav1.OwnerReference{{Kind: "Deployment", Name: "owner"}}
	}
	if pendingDeletion {
		now := metav1.Now()
		configmap.Finalizers = []string{"example.com/finalizer"}
		configmap.DeletionTimestamp = &now
	}
	return *configmap
}

func TestFindUnusedCommonChecks(t *testing.T) {
	exceptions := []ExceptionResource{{Namespace: testNamespace, ResourceName: "excepted"}}
	ignoreOwned := &filters.Options{IgnoreOwnerReferences: true}
	const usageReason = "usage was checked"

	cases := []struct {
		name       string
		configmap  corev1.ConfigMap
		checks     commonChecks
		wantReason string // empty if the resource must not be reported
	}{
		{"plain", createScanTestConfigmap("cm", nil, false, false), commonChecks{filterOpts: &filters.Options{}}, usageReason},
		{"marked as used", createScanTestConfigmap("cm", UsedLabels, false, true), commonChecks{filterOpts: &filters.Options{}}, ""},
		{"marked as unused", createScanTestConfigmap("cm", UnusedLabels, false, false), commonChecks{filterOpts: &filters.Options{}}, unusedLabelReason},
		{"pending deletion wins over the label", createScanTestConfigmap("cm", UnusedLabels, false, true), commonChecks{filterOpts: &filters.Options{}}, pendingDeletionReason},
		{"owned", createScanTestConfigmap("cm", nil, true, false), commonChecks{filterOpts: &filters.Options{}}, usageReason},
		{"owned and ignored", createScanTestConfigmap("cm", nil, true, false), commonChecks{filterOpts: ignoreOwned}, ""},
		{"owned, marked and ignored", createScanTestConfigmap("cm", UnusedLabels, true, false), commonChecks{filterOpts: ignoreOwned}, ""},
		{"owned, pending deletion and ignored", createScanTestConfigmap("cm", nil, true, true), commonChecks{filterOpts: ignoreOwned}, ""},
		{"exception", createScanTestConfigmap("excepted", nil, false, false), commonChecks{filterOpts: &filters.Options{}, exceptions: exceptions}, ""},
		{"exception marked as unused", createScanTestConfigmap("excepted", UnusedLabels, false, false), commonChecks{filterOpts: &filters.Options{}, exceptions: exceptions}, unusedLabelReason},
		{"exceptionsFirst skips marked", createScanTestConfigmap("excepted", UnusedLabels, false, false), commonChecks{filterOpts: &filters.Options{}, exceptions: exceptions, exceptionsFirst: true}, ""},
		{"exceptionsFirst skips pending deletion", createScanTestConfigmap("excepted", nil, false, true), commonChecks{filterOpts: &filters.Options{}, exceptions: exceptions, exceptionsFirst: true}, ""},
		{"ignoreFinalizers checks usage of pending deletion", createScanTestConfigmap("cm", nil, false, true), commonChecks{filterOpts: &filters.Options{}, ignoreFinalizers: true}, usageReason},
		{"ignoreFinalizers still reports marked", createScanTestConfigmap("cm", UnusedLabels, false, true), commonChecks{filterOpts: &filters.Options{}, ignoreFinalizers: true}, unusedLabelReason},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := findUnused([]corev1.ConfigMap{c.configmap}, c.checks, func(*corev1.ConfigMap) (string, bool, error) {
				return usageReason, true, nil
			})
			if err != nil {
				t.Fatalf("Unexpected error: %v", err)
			}

			var want []ResourceInfo
			if c.wantReason != "" {
				want = []ResourceInfo{{Name: c.configmap.Name, Reason: c.wantReason}}
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Expected %v, got %v", want, got)
			}
		})
	}
}

func TestOwnedJobsAndReplicaSets(t *testing.T) {
	for _, resource := range []struct {
		name      string
		ownerKind string
		scan      namespacedScan
		object    func(metav1.ObjectMeta) runtime.Object
	}{
		{"Job", "CronJob", processNamespaceJobs, func(meta metav1.ObjectMeta) runtime.Object {
			return &batchv1.Job{ObjectMeta: meta}
		}},
		{"ReplicaSet", "Deployment", processNamespaceReplicaSets, func(meta metav1.ObjectMeta) runtime.Object {
			replicas := int32(1)
			return &appsv1.ReplicaSet{ObjectMeta: meta, Spec: appsv1.ReplicaSetSpec{Replicas: &replicas}}
		}},
	} {
		t.Run(resource.name, func(t *testing.T) {
			owner := []metav1.OwnerReference{{Kind: resource.ownerKind, Name: "owner"}}
			marked := metav1.ObjectMeta{Name: "owned-marked", Namespace: testNamespace, Labels: UnusedLabels, OwnerReferences: owner}
			stuck := stuckMeta(testNamespace, "owned-stuck")
			stuck.OwnerReferences = owner
			standalone := metav1.ObjectMeta{Name: "standalone", Namespace: testNamespace, Labels: UnusedLabels}
			standaloneInfo := ResourceInfo{Name: standalone.Name, Reason: unusedLabelReason}

			for _, tc := range []struct {
				name        string
				ignoreOwned bool
				delete      bool
				want        []ResourceInfo
			}{
				{"with flag", true, false, []ResourceInfo{standaloneInfo}},
				{"without flag", false, false, []ResourceInfo{
					{Name: marked.Name, Reason: unusedLabelReason},
					{Name: stuck.Name, Reason: pendingDeletionReason},
					standaloneInfo,
				}},
				{"with flag and delete", true, true, nil},
			} {
				t.Run(tc.name, func(t *testing.T) {
					objects := []runtime.Object{resource.object(marked), resource.object(stuck)}
					if !tc.delete {
						objects = append(objects, resource.object(standalone))
					}
					clientset := fake.NewClientset(objects...)
					got, err := resource.scan(clientset, testNamespace, &filters.Options{IgnoreOwnerReferences: tc.ignoreOwned}, common.Opts{DeleteFlag: tc.delete, NoInteractive: true})
					if err != nil {
						t.Fatalf("Unexpected error: %v", err)
					}
					if !slices.Equal(got, tc.want) {
						t.Errorf("Expected %v, got %v", tc.want, got)
					}
					assertNoMutation(t, clientset)
				})
			}
		})
	}
}

func TestFindUnusedReportsEmptyReason(t *testing.T) {
	items := []corev1.ConfigMap{createScanTestConfigmap("cm", nil, false, false)}

	got, err := findUnused(items, commonChecks{filterOpts: &filters.Options{}}, func(*corev1.ConfigMap) (string, bool, error) {
		return "", true, nil
	})
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if want := []ResourceInfo{{Name: "cm"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Expected %v, got %v", want, got)
	}
}

func TestFindUnusedReturnsUsageError(t *testing.T) {
	items := []corev1.ConfigMap{createScanTestConfigmap("cm", nil, false, false)}
	usageErr := errors.New("lookup failed")

	got, err := findUnused(items, commonChecks{filterOpts: &filters.Options{}}, func(*corev1.ConfigMap) (string, bool, error) {
		return "unused", true, usageErr
	})
	if !errors.Is(err, usageErr) || got != nil {
		t.Errorf("Expected only the usage error, got %v, %v", got, err)
	}
}

func TestGetUnusedNamespacedEmptyNamespaces(t *testing.T) {
	clientset := fake.NewClientset(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: testNamespace}})
	scan := func(kubernetes.Interface, string, *filters.Options, common.Opts) ([]ResourceInfo, error) {
		return nil, nil
	}
	opts := common.Opts{GroupBy: "namespace", Verbose: true}

	output, err := getUnusedNamespaced("ConfigMap", scan, &filters.Options{Context: context.Background()}, clientset, "table", opts)
	if err != nil || !strings.Contains(output, testNamespace) {
		t.Errorf("Expected the empty namespace in the output, got %q, %v", output, err)
	}

	output, err = getUnusedNamespacedOmitEmpty("ConfigMap", scan, &filters.Options{Context: context.Background()}, clientset, "table", opts)
	if err != nil || output != "" {
		t.Errorf("Expected no output, got %q, %v", output, err)
	}
}
