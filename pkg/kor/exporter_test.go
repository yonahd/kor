package kor

import (
	"context"
	"strings"
	"testing"
	"time"

	dto "github.com/prometheus/client_model/go"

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
