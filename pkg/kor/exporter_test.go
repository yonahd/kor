package kor

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

func TestSetOrphanedResourceMetricsGroupByNamespace(t *testing.T) {
	orphanedResourcesGauge.Reset()

	data := map[string]map[string][]string{
		"default": {
			"ConfigMap": {"script"},
		},
	}

	setOrphanedResourceMetrics(data, "namespace")

	metric := &dto.Metric{}
	if err := orphanedResourcesGauge.WithLabelValues("ConfigMap", "default", "script").Write(metric); err != nil {
		t.Fatalf("failed writing metric: %v", err)
	}
	value := metric.GetGauge().GetValue()
	if value != 1 {
		t.Fatalf("expected metric value 1, got %v", value)
	}
}

func TestSetOrphanedResourceMetricsGroupByResource(t *testing.T) {
	orphanedResourcesGauge.Reset()

	data := map[string]map[string][]string{
		"ConfigMap": {
			"default": {"script"},
		},
	}

	setOrphanedResourceMetrics(data, "resource")

	metric := &dto.Metric{}
	if err := orphanedResourcesGauge.WithLabelValues("ConfigMap", "default", "script").Write(metric); err != nil {
		t.Fatalf("failed writing metric: %v", err)
	}
	value := metric.GetGauge().GetValue()
	if value != 1 {
		t.Fatalf("expected metric value 1, got %v", value)
	}
}

func TestGetUnusedResourcesAll(t *testing.T) {
	clientset := createTestMultiResources(t)

	filterOpts := &filters.Options{
		IncludeNamespaces: []string{testNamespace},
	}
	opts := common.Opts{GroupBy: "namespace"}
	output, err := getUnusedResources(filterOpts, clientset, nil, nil, "json", opts, nil)
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if !strings.Contains(output, "configmap-1") {
		t.Errorf("Expected configmap-1 in output, got %s", output)
	}
}

func TestGetUnusedResourcesAllExplicit(t *testing.T) {
	clientset := createTestMultiResources(t)

	filterOpts := &filters.Options{
		IncludeNamespaces: []string{testNamespace},
	}
	opts := common.Opts{GroupBy: "namespace"}
	output, err := getUnusedResources(filterOpts, clientset, nil, nil, "json", opts, []string{"all"})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if !strings.Contains(output, "configmap-1") {
		t.Errorf("Expected configmap-1 in output, got %s", output)
	}
}

func TestGetUnusedResourcesSpecific(t *testing.T) {
	clientset := createTestMultiResources(t)

	opts := common.Opts{GroupBy: "namespace"}
	output, err := getUnusedResources(&filters.Options{}, clientset, nil, nil, "json", opts, []string{"configmap"})
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if !strings.Contains(output, "configmap-1") {
		t.Errorf("Expected configmap-1 in output, got %s", output)
	}
}

func TestCollectCycleTimeoutIsPerCycle(t *testing.T) {
	clientset := createTestMultiResources(t)
	filterOpts := &filters.Options{}
	opts := common.Opts{GroupBy: "namespace", Timeout: time.Minute}

	for cycle := 1; cycle <= 2; cycle++ {
		output, err := collectCycle(context.Background(), filterOpts, clientset, nil, nil, "json", opts, []string{"configmap"})
		if err != nil {
			t.Fatalf("cycle %d: expected no error, got %v", cycle, err)
		}
		if !strings.Contains(output, "configmap-1") {
			t.Errorf("cycle %d: expected configmap-1 in output, got %s", cycle, output)
		}
		if _, ok := filterOpts.Context.Deadline(); !ok {
			t.Errorf("cycle %d: expected a deadline on the cycle context", cycle)
		}
		if filterOpts.Context.Err() == nil {
			t.Errorf("cycle %d: expected the cycle context to be released after the cycle", cycle)
		}
	}
}

func TestCollectCycleWithoutTimeout(t *testing.T) {
	clientset := createTestMultiResources(t)
	filterOpts := &filters.Options{}
	base := context.Background()

	if _, err := collectCycle(base, filterOpts, clientset, nil, nil, "json", common.Opts{GroupBy: "namespace"}, []string{"configmap"}); err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}
	if filterOpts.Context != base {
		t.Errorf("Expected the base context to be used unchanged when no timeout is set")
	}
}

func TestExportCycleKeepsMetricsWhenCycleTimesOut(t *testing.T) {
	clientset := createTestMultiResources(t)
	opts := common.Opts{GroupBy: "namespace", Timeout: 50 * time.Millisecond}
	resources := []string{"configmap"}

	orphanedResourcesGauge.Reset()
	t.Cleanup(orphanedResourcesGauge.Reset)

	if err := exportCycle(context.Background(), &filters.Options{}, clientset, nil, nil, "json", opts, resources); err != nil {
		t.Fatalf("first cycle: expected no error, got %v", err)
	}
	before := countSeries(orphanedResourcesGauge)
	if before == 0 {
		t.Fatal("first cycle: expected exported metrics")
	}

	// Make the API slower than the cycle timeout, as a slow API server would.
	clientset.PrependReactor("list", "configmaps", func(k8stesting.Action) (bool, runtime.Object, error) {
		time.Sleep(4 * opts.Timeout)
		return false, nil, nil
	})

	err := exportCycle(context.Background(), &filters.Options{}, clientset, nil, nil, "json", opts, resources)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timed-out cycle: expected context.DeadlineExceeded, got %v", err)
	}
	if after := countSeries(orphanedResourcesGauge); after != before {
		t.Fatalf("timed-out cycle: expected the previous %d metrics to be kept, got %d", before, after)
	}
}

func TestCollectCycleFindsNewNamespaces(t *testing.T) {
	clientset := fake.NewClientset(
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: testNamespace}},
		CreateTestConfigMap(testNamespace, "configmap-1", AppLabels),
	)
	filterOpts := &filters.Options{}

	collect := func() map[string]map[string][]string {
		t.Helper()
		output, err := collectCycle(context.Background(), filterOpts, clientset, nil, nil, "json", common.Opts{GroupBy: "namespace"}, []string{"configmap"})
		if err != nil {
			t.Fatalf("collectCycle returned error: %v", err)
		}
		var data map[string]map[string][]string
		if err := json.Unmarshal([]byte(output), &data); err != nil {
			t.Fatalf("Error unmarshaling output: %v", err)
		}
		return data
	}

	want := map[string]map[string][]string{testNamespace: {"ConfigMap": {"configmap-1"}}}
	if got := collect(); !reflect.DeepEqual(got, want) {
		t.Fatalf("first cycle: got %v, want %v", got, want)
	}

	newNamespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "new-namespace"}}
	if _, err := clientset.CoreV1().Namespaces().Create(context.Background(), newNamespace, metav1.CreateOptions{}); err != nil {
		t.Fatalf("Error creating namespace: %v", err)
	}
	newConfigMap := CreateTestConfigMap("new-namespace", "configmap-2", AppLabels)
	if _, err := clientset.CoreV1().ConfigMaps("new-namespace").Create(context.Background(), newConfigMap, metav1.CreateOptions{}); err != nil {
		t.Fatalf("Error creating ConfigMap: %v", err)
	}

	want["new-namespace"] = map[string][]string{"ConfigMap": {"configmap-2"}}
	if got := collect(); !reflect.DeepEqual(got, want) {
		t.Errorf("second cycle: got %v, want %v", got, want)
	}
}

func countSeries(c prometheus.Collector) int {
	ch := make(chan prometheus.Metric)
	go func() {
		c.Collect(ch)
		close(ch)
	}()
	n := 0
	for range ch {
		n++
	}
	return n
}

func TestServeMetricsStopsWhenContextCancelled(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- serveMetrics(ctx, ln, "/kor/metrics") }()

	resp, err := http.Get("http://" + ln.Addr().String() + "/kor/metrics")
	if err != nil {
		t.Fatalf("GET /kor/metrics: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /kor/metrics: status %d", resp.StatusCode)
	}
	if !strings.Contains(string(body), "go_goroutines") {
		t.Fatalf("GET /kor/metrics: unexpected body %q", body)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serveMetrics returned error after cancel: %v", err)
		}
	case <-time.After(exporterShutdownTimeout + time.Second):
		t.Fatal("serveMetrics did not return after its context was cancelled")
	}

	if _, err := net.DialTimeout("tcp", ln.Addr().String(), time.Second); err == nil {
		t.Fatal("metrics listener still accepts connections after shutdown")
	}
}

func TestServeMetricsReturnsServeError(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	_ = ln.Close()

	if err := serveMetrics(context.Background(), ln, DefaultExporterMetricsPath); err == nil {
		t.Fatal("expected an error when serving on a closed listener")
	}
}

func TestMetricsHandlerPath(t *testing.T) {
	for _, metricsPath := range []string{"/", "/custom/kor-metrics", "/{braces"} {
		t.Run(metricsPath, func(t *testing.T) {
			handler := metricsHandler(metricsPath)
			for path, want := range map[string]int{
				metricsPath:                http.StatusOK,
				DefaultExporterMetricsPath: http.StatusNotFound,
			} {
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
				if rec.Code != want {
					t.Errorf("GET %s: expected status %d, got %d", path, want, rec.Code)
				}
			}
		})
	}
}

func TestValidateMetricsPath(t *testing.T) {
	for path, valid := range map[string]bool{
		"/metrics":     true,
		"/":            true,
		"/a/b":         true,
		"":             false,
		"metrics":      false,
		"/metrics?a=b": false,
		"/metrics#a":   false,
	} {
		if err := ValidateMetricsPath(path); (err == nil) != valid {
			t.Errorf("ValidateMetricsPath(%q): expected valid=%v, got error %v", path, valid, err)
		}
	}
}

func TestExporterIgnoresShowReason(t *testing.T) {
	// One cycle is enough: the collector must not run again during the cleanup.
	t.Setenv("EXPORTER_INTERVAL", "10")
	orphanedResourcesGauge.Reset()
	t.Cleanup(orphanedResourcesGauge.Reset)
	stderr, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stderr.Close() })
	origStderr := os.Stderr
	os.Stderr = stderr
	t.Cleanup(func() { os.Stderr = origStderr })

	clientset := fake.NewClientset(
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: testNamespace}},
		CreateTestConfigMap(testNamespace, "configmap-1", AppLabels),
	)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		Exporter(&filters.Options{Context: ctx}, clientset, nil, nil, "json", common.Opts{GroupBy: "namespace", ShowReason: true}, []string{"configmap"}, 0, "/metrics")
	}()

	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		metric := &dto.Metric{}
		if err := orphanedResourcesGauge.WithLabelValues("ConfigMap", testNamespace, "configmap-1").Write(metric); err != nil {
			t.Fatalf("failed writing metric: %v", err)
		}
		if metric.GetGauge().GetValue() == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for ConfigMap metric to be exported as 1")
		}
	}

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Exporter did not return after context was cancelled")
	}
	captured, err := os.ReadFile(stderr.Name())
	if err != nil || !strings.Contains(string(captured), "--show-reason is not supported") {
		t.Errorf("expected stderr to contain %q, got %q (err=%v)", "--show-reason is not supported", captured, err)
	}
}
