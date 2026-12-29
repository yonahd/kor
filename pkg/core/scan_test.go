package core

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/testutils"
)

func createScanTestConfigmap(name string, labels map[string]string, owned, pendingDeletion bool) corev1.ConfigMap {
	configmap := testutils.CreateTestConfigmap(testutils.TestNamespace, name, labels)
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
	exceptions := []ExceptionResource{{Namespace: testutils.TestNamespace, ResourceName: "excepted"}}
	ignoreOwned := &filters.Options{IgnoreOwnerReferences: true}
	const usageReason = "usage was checked"

	cases := []struct {
		name       string
		configmap  corev1.ConfigMap
		checks     CommonChecks
		wantReason string // empty if the resource must not be reported
	}{
		{"plain", createScanTestConfigmap("cm", nil, false, false), CommonChecks{FilterOpts: &filters.Options{}}, usageReason},
		{"marked as used", createScanTestConfigmap("cm", testutils.UsedLabels, false, true), CommonChecks{FilterOpts: &filters.Options{}}, ""},
		{"marked as unused", createScanTestConfigmap("cm", testutils.UnusedLabels, false, false), CommonChecks{FilterOpts: &filters.Options{}}, UnusedLabelReason},
		{"pending deletion wins over the label", createScanTestConfigmap("cm", testutils.UnusedLabels, false, true), CommonChecks{FilterOpts: &filters.Options{}}, PendingDeletionReason},
		{"owned", createScanTestConfigmap("cm", nil, true, false), CommonChecks{FilterOpts: &filters.Options{}}, usageReason},
		{"owned and ignored", createScanTestConfigmap("cm", nil, true, false), CommonChecks{FilterOpts: ignoreOwned}, ""},
		{"owned, marked and ignored", createScanTestConfigmap("cm", testutils.UnusedLabels, true, false), CommonChecks{FilterOpts: ignoreOwned}, ""},
		{"reportMarkedOwned reports marked", createScanTestConfigmap("cm", testutils.UnusedLabels, true, false), CommonChecks{FilterOpts: ignoreOwned, ReportMarkedOwned: true}, UnusedLabelReason},
		{"reportMarkedOwned reports pending deletion", createScanTestConfigmap("cm", nil, true, true), CommonChecks{FilterOpts: ignoreOwned, ReportMarkedOwned: true}, PendingDeletionReason},
		{"reportMarkedOwned skips the rest", createScanTestConfigmap("cm", nil, true, false), CommonChecks{FilterOpts: ignoreOwned, ReportMarkedOwned: true}, ""},
		{"exception", createScanTestConfigmap("excepted", nil, false, false), CommonChecks{FilterOpts: &filters.Options{}, Exceptions: exceptions}, ""},
		{"exception marked as unused", createScanTestConfigmap("excepted", testutils.UnusedLabels, false, false), CommonChecks{FilterOpts: &filters.Options{}, Exceptions: exceptions}, UnusedLabelReason},
		{"exceptionsFirst skips marked", createScanTestConfigmap("excepted", testutils.UnusedLabels, false, false), CommonChecks{FilterOpts: &filters.Options{}, Exceptions: exceptions, ExceptionsFirst: true}, ""},
		{"exceptionsFirst skips pending deletion", createScanTestConfigmap("excepted", nil, false, true), CommonChecks{FilterOpts: &filters.Options{}, Exceptions: exceptions, ExceptionsFirst: true}, ""},
		{"ignoreFinalizers checks usage of pending deletion", createScanTestConfigmap("cm", nil, false, true), CommonChecks{FilterOpts: &filters.Options{}, IgnoreFinalizers: true}, usageReason},
		{"ignoreFinalizers still reports marked", createScanTestConfigmap("cm", testutils.UnusedLabels, false, true), CommonChecks{FilterOpts: &filters.Options{}, IgnoreFinalizers: true}, UnusedLabelReason},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := FindUnused([]corev1.ConfigMap{c.configmap}, c.checks, func(*corev1.ConfigMap) (string, bool, error) {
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

func TestFindUnusedReportsEmptyReason(t *testing.T) {
	items := []corev1.ConfigMap{createScanTestConfigmap("cm", nil, false, false)}

	got, err := FindUnused(items, CommonChecks{FilterOpts: &filters.Options{}}, func(*corev1.ConfigMap) (string, bool, error) {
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

	got, err := FindUnused(items, CommonChecks{FilterOpts: &filters.Options{}}, func(*corev1.ConfigMap) (string, bool, error) {
		return "unused", true, usageErr
	})
	if !errors.Is(err, usageErr) || got != nil {
		t.Errorf("Expected only the usage error, got %v, %v", got, err)
	}
}

func TestGetUnusedNamespacedEmptyNamespaces(t *testing.T) {
	clientset := fake.NewClientset(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: testutils.TestNamespace}})
	scan := func(kubernetes.Interface, string, *filters.Options, common.Opts) ([]ResourceInfo, error) {
		return nil, nil
	}
	opts := common.Opts{GroupBy: "namespace", Verbose: true}

	output, err := GetUnusedNamespaced("ConfigMap", scan, &filters.Options{Context: context.Background()}, clientset, "table", opts)
	if err != nil || !strings.Contains(output, testutils.TestNamespace) {
		t.Errorf("Expected the empty namespace in the output, got %q, %v", output, err)
	}

	output, err = GetUnusedNamespacedOmitEmpty("ConfigMap", scan, &filters.Options{Context: context.Background()}, clientset, "table", opts)
	if err != nil || output != "" {
		t.Errorf("Expected no output, got %q, %v", output, err)
	}
}
