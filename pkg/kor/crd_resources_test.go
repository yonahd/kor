package kor

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/testutils"
)

func orphanServiceMonitorSpec() map[string]any {
	return map[string]any{
		"selector":  map[string]any{"matchLabels": map[string]any{"app": "gone"}},
		"endpoints": []any{map[string]any{"port": "metrics"}},
	}
}

func TestGetUnusedAllIncludeCRDs(t *testing.T) {
	for _, includeCRDs := range []bool{false, true} {
		clientset := createTestAllClientset(t)
		apiExtClient, _ := testutils.CreateTestCRDs(t)
		dynamicClient := testutils.CreateTestServiceMonitorClient(testutils.CreateTestServiceMonitor(testutils.TestNamespace, "orphan", orphanServiceMonitorSpec()))

		opts := common.Opts{GroupBy: "namespace", IncludeCRDs: includeCRDs}
		output, err := GetUnusedAllNamespaced(&filters.Options{}, clientset, dynamicClient, "json", opts)
		if err != nil {
			t.Fatalf("Error calling GetUnusedAllNamespaced: %v", err)
		}
		var got map[string]map[string][]string
		if err := json.Unmarshal([]byte(output), &got); err != nil {
			t.Fatalf("Error unmarshaling output: %v", err)
		}
		var want []string
		if includeCRDs {
			want = []string{"orphan"}
		}
		if monitors := got[testutils.TestNamespace]["ServiceMonitor"]; !reflect.DeepEqual(monitors, want) {
			t.Errorf("IncludeCRDs=%v: expected ServiceMonitors %v, got %v", includeCRDs, want, monitors)
		}
		if !includeCRDs && len(dynamicClient.Actions()) != 0 {
			t.Errorf("Expected no custom resource requests without IncludeCRDs, got %v", dynamicClient.Actions())
		}

		// CRD definitions are a regular resource, reported with and without the flag
		_, crdDynamicClient := testutils.CreateTestCRDs(t)
		output, err = GetUnusedAllNonNamespaced(&filters.Options{}, clientset, apiExtClient, crdDynamicClient, "json", opts)
		if err != nil {
			t.Fatalf("Error calling GetUnusedAllNonNamespaced: %v", err)
		}
		got = nil
		if err := json.Unmarshal([]byte(output), &got); err != nil {
			t.Fatalf("Error unmarshaling output: %v", err)
		}
		if len(got[""]["Crd"]) != 2 {
			t.Errorf("IncludeCRDs=%v: expected 2 unused CRDs, got %v", includeCRDs, got[""]["Crd"])
		}
	}
}

func TestGetUnusedMultiServiceMonitor(t *testing.T) {
	// Naming the resource is enough, --include-crds only affects "all"
	for _, name := range []string{"servicemonitor", "servicemonitors", "smon"} {
		clientset := createTestMultiResources(t)
		core.ResourceKindList["servicemonitor"] = core.ResourceKind{Plural: "servicemonitors", ShortNames: []string{"smon"}}
		dynamicClient := testutils.CreateTestServiceMonitorClient(testutils.CreateTestServiceMonitor(testutils.TestNamespace, "orphan", orphanServiceMonitorSpec()))

		opts := common.Opts{GroupBy: "namespace", DeleteFlag: true, NoInteractive: true}
		output, err := GetUnusedMulti("cm,"+name, &filters.Options{}, clientset, nil, dynamicClient, "json", opts)
		if err != nil {
			t.Fatalf("Error calling GetUnusedMulti: %v", err)
		}
		var got map[string]map[string][]string
		if err := json.Unmarshal([]byte(output), &got); err != nil {
			t.Fatalf("Error unmarshaling output: %v", err)
		}
		want := map[string]map[string][]string{testutils.TestNamespace: {
			"ConfigMap":      {"configmap-1-DELETED"},
			"ServiceMonitor": {"orphan-DELETED"},
		}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: expected %v, got %v", name, want, got)
		}

		deletes := 0
		for _, action := range dynamicClient.Actions() {
			if action.GetVerb() == "delete" {
				deletes++
			}
		}
		if deletes != 1 {
			t.Errorf("%s: expected one delete call, got %d", name, deletes)
		}
	}
}
