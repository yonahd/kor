package kor

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	k8stesting "k8s.io/client-go/testing"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kor/resources"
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
		if _, reported := got[testutils.TestNamespace]["ServiceMonitor"]; reported != includeCRDs {
			t.Errorf("IncludeCRDs=%v: expected ServiceMonitor in output to be %v", includeCRDs, includeCRDs)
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

// Most clusters don't have the Prometheus Operator. That must not change or remove
// any result, whatever the API server answers for the missing type.
func TestResultsWithoutServiceMonitorCRD(t *testing.T) {
	gr := core.ServiceMonitorGVR.GroupResource()
	answers := map[string]error{
		"not found": apierrors.NewNotFound(gr, ""),
		"forbidden": apierrors.NewForbidden(gr, "", nil),
	}
	runs := map[string]func(clientset kubernetes.Interface, dynamicClient dynamic.Interface) (string, error){
		"all": func(clientset kubernetes.Interface, dynamicClient dynamic.Interface) (string, error) {
			return GetUnusedAllNamespaced(&filters.Options{}, clientset, dynamicClient, "json", common.Opts{GroupBy: "namespace"})
		},
		"multi": func(clientset kubernetes.Interface, dynamicClient dynamic.Interface) (string, error) {
			return GetUnusedMulti("configmap,secret", &filters.Options{}, clientset, nil, dynamicClient, "json", common.Opts{GroupBy: "namespace"})
		},
		"configmap": func(clientset kubernetes.Interface, dynamicClient dynamic.Interface) (string, error) {
			return resources.GetUnusedConfigmaps(&filters.Options{}, clientset, dynamicClient, "json", common.Opts{GroupBy: "namespace"})
		},
		"secret": func(clientset kubernetes.Interface, dynamicClient dynamic.Interface) (string, error) {
			return resources.GetUnusedSecrets(&filters.Options{}, clientset, dynamicClient, "json", common.Opts{GroupBy: "namespace"})
		},
	}

	for runName, run := range runs {
		clientset := createTestMultiResources(t)
		if _, err := clientset.CoreV1().Secrets(testutils.TestNamespace).Create(context.TODO(), testutils.CreateTestSecret(testutils.TestNamespace, "secret-1", testutils.AppLabels), metav1.CreateOptions{}); err != nil {
			t.Fatalf("Error creating fake secret: %v", err)
		}
		want, err := run(clientset, testutils.CreateTestServiceMonitorClient())
		if err != nil {
			t.Fatalf("%s: %v", runName, err)
		}
		if !strings.Contains(want, "configmap-1") && !strings.Contains(want, "secret-1") {
			t.Fatalf("%s: expected unused resources, got %s", runName, want)
		}

		for answer, apiErr := range answers {
			dynamicClient := testutils.CreateTestServiceMonitorClient()
			dynamicClient.PrependReactor("list", "servicemonitors", func(k8stesting.Action) (bool, runtime.Object, error) {
				return true, nil, apiErr
			})
			got, err := run(clientset, dynamicClient)
			if err != nil {
				t.Errorf("%s, %s: expected no error, got %v", runName, answer, err)
			}
			if got != want {
				t.Errorf("%s, %s: expected %s, got %s", runName, answer, want, got)
			}
		}
	}
}

func TestServiceMonitorReferencesCountWithoutIncludeCRDs(t *testing.T) {
	spec := map[string]any{"endpoints": []any{map[string]any{"tlsConfig": map[string]any{
		"ca": map[string]any{"configMap": map[string]any{"name": "configmap-1", "key": "ca.crt"}},
	}}}}
	clientset := createTestMultiResources(t)
	dynamicClient := testutils.CreateTestServiceMonitorClient(testutils.CreateTestServiceMonitor(testutils.TestNamespace, "monitor", spec))

	output, err := GetUnusedAllNamespaced(&filters.Options{}, clientset, dynamicClient, "json", common.Opts{GroupBy: "namespace", DeleteFlag: true, NoInteractive: true})
	if err != nil {
		t.Fatalf("Error calling GetUnusedAllNamespaced: %v", err)
	}
	if strings.Contains(output, "configmap-1") {
		t.Errorf("Expected configmap-1 to be in use, got %s", output)
	}
	if _, err := clientset.CoreV1().ConfigMaps(testutils.TestNamespace).Get(context.TODO(), "configmap-1", metav1.GetOptions{}); err != nil {
		t.Errorf("Expected configmap-1 to be kept, got %v", err)
	}
}
