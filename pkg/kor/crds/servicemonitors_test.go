package crds

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/testutils"
)

const (
	noServiceReason = "ServiceMonitor does not select any Service"
	noPortReason    = "ServiceMonitor endpoints do not match any port of the selected Services"
	otherNamespace  = "other-namespace"
)

func createTestServiceMonitorClientset() *fake.Clientset {
	web := testutils.CreateTestService(testutils.TestNamespace, "web")
	web.Labels = map[string]string{"app": "web"}
	web.Spec.Ports = []corev1.ServicePort{{Name: "metrics", Port: 8080}}
	remote := testutils.CreateTestService(otherNamespace, "remote")
	remote.Labels = map[string]string{"app": "remote"}
	remote.Spec.Ports = []corev1.ServicePort{{Name: "metrics", Port: 8080}}
	return fake.NewClientset(
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: testutils.TestNamespace}},
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: otherNamespace}},
		web, remote,
	)
}

func monitorSpec(app, port string) map[string]any {
	return map[string]any{
		"selector":  map[string]any{"matchLabels": map[string]any{"app": app}},
		"endpoints": []any{map[string]any{"port": port}},
	}
}

func with(spec map[string]any, key string, value any) map[string]any {
	spec[key] = value
	return spec
}

func TestProcessNamespaceServiceMonitors(t *testing.T) {
	expression := func(operator string) map[string]any {
		return map[string]any{"matchExpressions": []any{map[string]any{"key": "app", "operator": operator, "values": []any{"web"}}}}
	}

	for _, tc := range []struct {
		name   string
		spec   map[string]any
		mutate func(*unstructured.Unstructured)
		opts   *filters.Options
		reason string // empty when the ServiceMonitor is in use
	}{
		{name: "matching service and port", spec: monitorSpec("web", "metrics")},
		{name: "no matching service", spec: monitorSpec("gone", "metrics"), reason: noServiceReason},
		{name: "no matching port", spec: monitorSpec("web", "gone"), reason: noPortReason},
		{name: "one of two endpoints matches", spec: with(monitorSpec("web", ""), "endpoints", []any{map[string]any{"port": "gone"}, map[string]any{"port": "metrics"}})},
		{name: "targetPort name is assumed to match", spec: with(monitorSpec("web", ""), "endpoints", []any{map[string]any{"targetPort": "anything"}})},
		{name: "targetPort number is assumed to match", spec: with(monitorSpec("web", ""), "endpoints", []any{map[string]any{"targetPort": int64(9090)}})},
		{name: "no endpoints", spec: with(monitorSpec("web", ""), "endpoints", []any{}), reason: noPortReason},
		{name: "empty selector matches every service", spec: with(monitorSpec("", "metrics"), "selector", map[string]any{})},
		{name: "matchExpressions match", spec: with(monitorSpec("", "metrics"), "selector", expression("In"))},
		{name: "matchExpressions do not match", spec: with(monitorSpec("", "metrics"), "selector", expression("NotIn")), reason: noServiceReason},
		{name: "invalid selector is treated as used", spec: with(monitorSpec("", "metrics"), "selector", expression("Bogus"))},
		{name: "malformed spec is treated as used", spec: with(monitorSpec("gone", "metrics"), "endpoints", "bogus")},
		{name: "service in another namespace is not selected by default", spec: monitorSpec("remote", "metrics"), reason: noServiceReason},
		{name: "namespaceSelector matchNames", spec: with(monitorSpec("remote", "metrics"), "namespaceSelector", map[string]any{"matchNames": []any{otherNamespace}})},
		{name: "matchNames replaces the own namespace", spec: with(monitorSpec("web", "metrics"), "namespaceSelector", map[string]any{"matchNames": []any{otherNamespace}}), reason: noServiceReason},
		{name: "namespaceSelector any", spec: with(monitorSpec("remote", "metrics"), "namespaceSelector", map[string]any{"any": true})},
		{
			name: "marked as used", spec: monitorSpec("gone", "metrics"),
			mutate: func(m *unstructured.Unstructured) { m.SetLabels(testutils.UsedLabels) },
		},
		{
			name: "marked as unused", spec: monitorSpec("web", "metrics"), reason: "Marked with unused label",
			mutate: func(m *unstructured.Unstructured) { m.SetLabels(testutils.UnusedLabels) },
		},
		{
			name: "pending deletion", spec: monitorSpec("web", "metrics"), reason: core.PendingDeletionReason,
			mutate: func(m *unstructured.Unstructured) {
				m.SetFinalizers([]string{"example.com/finalizer"})
				m.SetDeletionTimestamp(&metav1.Time{Time: time.Now()})
			},
		},
		{
			name: "owner references are ignored on request", spec: monitorSpec("gone", "metrics"),
			mutate: func(m *unstructured.Unstructured) {
				m.SetOwnerReferences([]metav1.OwnerReference{{Kind: "Deployment", Name: "owner"}})
			},
			opts: &filters.Options{IgnoreOwnerReferences: true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			monitor := testutils.CreateTestServiceMonitor(testutils.TestNamespace, "monitor", tc.spec)
			if tc.mutate != nil {
				tc.mutate(monitor)
			}
			filterOpts := tc.opts
			if filterOpts == nil {
				filterOpts = &filters.Options{}
			}

			services := newServiceLister(context.Background(), createTestServiceMonitorClientset())
			got, err := processNamespaceServiceMonitors(testutils.CreateTestServiceMonitorClient(monitor), services, testutils.TestNamespace, filterOpts, common.Opts{})
			if err != nil {
				t.Fatalf("Expected no error, got %v", err)
			}

			var want []core.ResourceInfo
			if tc.reason != "" {
				want = []core.ResourceInfo{{Name: "monitor", Reason: tc.reason}}
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Expected %v, got %v", want, got)
			}
		})
	}
}

func TestProcessNamespaceServiceMonitorsCRDNotInstalled(t *testing.T) {
	dynamicClient := testutils.CreateTestServiceMonitorClient()
	dynamicClient.PrependReactor("list", "servicemonitors", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewNotFound(core.ServiceMonitorGVR.GroupResource(), "")
	})

	services := newServiceLister(context.Background(), fake.NewClientset())
	got, err := processNamespaceServiceMonitors(dynamicClient, services, testutils.TestNamespace, &filters.Options{}, common.Opts{})
	if err != nil || len(got) != 0 {
		t.Errorf("Expected no results and no error, got %v, %v", got, err)
	}
}

func TestProcessNamespaceServiceMonitorsServicesForbidden(t *testing.T) {
	// Not being able to look for the Services does not prove they are missing
	clientset := createTestServiceMonitorClientset()
	clientset.PrependReactor("list", "services", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, apierrors.NewForbidden(corev1.Resource("services"), "", errors.New("no access"))
	})
	dynamicClient := testutils.CreateTestServiceMonitorClient(testutils.CreateTestServiceMonitor(testutils.TestNamespace, "monitor", monitorSpec("gone", "metrics")))

	got, err := processNamespaceServiceMonitors(dynamicClient, newServiceLister(context.Background(), clientset), testutils.TestNamespace, &filters.Options{}, common.Opts{DeleteFlag: true, NoInteractive: true})
	if err != nil || len(got) != 0 {
		t.Errorf("Expected no results and no error, got %v, %v", got, err)
	}
}

func TestProcessNamespaceServiceMonitorsListsServicesOnce(t *testing.T) {
	clientset := createTestServiceMonitorClientset()
	dynamicClient := testutils.CreateTestServiceMonitorClient(
		testutils.CreateTestServiceMonitor(testutils.TestNamespace, "one", monitorSpec("gone", "metrics")),
		testutils.CreateTestServiceMonitor(testutils.TestNamespace, "two", monitorSpec("web", "metrics")),
	)
	if _, err := processNamespaceServiceMonitors(dynamicClient, newServiceLister(context.Background(), clientset), testutils.TestNamespace, &filters.Options{}, common.Opts{}); err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	count := 0
	for _, action := range clientset.Actions() {
		if action.Matches("list", "services") {
			count++
		}
	}
	if count != 1 {
		t.Errorf("Expected Services to be listed once, got %d", count)
	}
}

func TestProcessNamespaceServiceMonitorsDelete(t *testing.T) {
	stuck := testutils.CreateTestServiceMonitor(testutils.TestNamespace, "stuck", monitorSpec("web", "metrics"))
	stuck.SetFinalizers([]string{"example.com/finalizer"})
	stuck.SetDeletionTimestamp(&metav1.Time{Time: time.Now()})
	dynamicClient := testutils.CreateTestServiceMonitorClient(
		stuck,
		testutils.CreateTestServiceMonitor(testutils.TestNamespace, "orphan", monitorSpec("gone", "metrics")),
		testutils.CreateTestServiceMonitor(testutils.TestNamespace, "used", monitorSpec("web", "metrics")),
	)

	services := newServiceLister(context.Background(), createTestServiceMonitorClientset())
	got, err := processNamespaceServiceMonitors(dynamicClient, services, testutils.TestNamespace, &filters.Options{}, common.Opts{DeleteFlag: true, NoInteractive: true})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	want := []core.ResourceInfo{{Name: "orphan-DELETED", Reason: noServiceReason}, {Name: "stuck-DELETED", Reason: core.PendingDeletionReason}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Expected %v, got %v", want, got)
	}

	monitors := dynamicClient.Resource(core.ServiceMonitorGVR).Namespace(testutils.TestNamespace)
	if _, err := monitors.Get(context.Background(), "orphan", metav1.GetOptions{}); !apierrors.IsNotFound(err) {
		t.Errorf("Expected orphan to be deleted, got %v", err)
	}
	if _, err := monitors.Get(context.Background(), "used", metav1.GetOptions{}); err != nil {
		t.Errorf("Expected used to be kept, got %v", err)
	}
	object, err := monitors.Get(context.Background(), "stuck", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("Error getting stuck: %v", err)
	}
	if len(object.GetFinalizers()) != 0 {
		t.Errorf("Expected the finalizers to be cleared, got %v", object.GetFinalizers())
	}
}

func TestDeleteResourceUnsupportedType(t *testing.T) {
	diff := []core.ResourceInfo{{Name: "something"}}
	got, err := DeleteResource(context.Background(), diff, testutils.CreateTestServiceMonitorClient(), "", "Unknown", true)
	if err == nil || !reflect.DeepEqual(got, diff) {
		t.Errorf("Expected an error and unchanged entries, got %v, %v", got, err)
	}
}

func TestGetUnusedServiceMonitors(t *testing.T) {
	dynamicClient := testutils.CreateTestServiceMonitorClient(testutils.CreateTestServiceMonitor(testutils.TestNamespace, "orphan", monitorSpec("gone", "metrics")))

	for _, tc := range []struct{ groupBy, outer, inner string }{
		{"namespace", testutils.TestNamespace, "ServiceMonitor"},
		{"resource", "ServiceMonitor", testutils.TestNamespace},
	} {
		output, err := GetUnusedServiceMonitors(&filters.Options{}, createTestServiceMonitorClientset(), dynamicClient, "json", common.Opts{GroupBy: tc.groupBy})
		if err != nil {
			t.Fatalf("Error calling GetUnusedServiceMonitors: %v", err)
		}
		var got map[string]map[string][]string
		if err := json.Unmarshal([]byte(output), &got); err != nil {
			t.Fatalf("Error unmarshaling output: %v", err)
		}
		want := map[string]map[string][]string{tc.outer: {tc.inner: {"orphan"}}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("Expected %v, got %v", want, got)
		}
	}

	output, err := GetUnusedServiceMonitors(&filters.Options{}, createTestServiceMonitorClientset(), dynamicClient, "table", common.Opts{GroupBy: "namespace", ShowReason: true})
	if err != nil || !strings.Contains(output, "orphan") || !strings.Contains(output, "REASON") {
		t.Errorf("Expected orphan and a reason in the table, got %v:\n%s", err, output)
	}
}
