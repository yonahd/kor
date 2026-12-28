package resources

import (
	"context"
	"errors"
	"slices"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/testutils"
)

func noServiceMonitors() *serviceMonitorReferences {
	return newServiceMonitorReferences(context.Background(), testutils.CreateTestServiceMonitorClient())
}

func keySelector(name string) map[string]any {
	return map[string]any{"name": name, "key": "key"}
}

func TestServiceMonitorReferences(t *testing.T) {
	spec := map[string]any{
		"selector": map[string]any{"matchLabels": map[string]any{"name": "app", "key": "value-of-a-label"}},
		"endpoints": []any{
			map[string]any{
				"port":              "metrics",
				"basicAuth":         map[string]any{"username": keySelector("user"), "password": keySelector("password")},
				"authorization":     map[string]any{"type": "Bearer", "credentials": keySelector("credentials")},
				"bearerTokenSecret": keySelector("bearer"),
				"tlsConfig": map[string]any{
					"ca":        map[string]any{"configMap": keySelector("ca")},
					"cert":      map[string]any{"secret": keySelector("cert")},
					"keySecret": keySelector("tls-key"),
				},
			},
			map[string]any{"oauth2": map[string]any{
				"clientId":           map[string]any{"configMap": keySelector("client-id")},
				"clientSecret":       keySelector("client-secret"),
				"proxyConnectHeader": map[string]any{"Proxy-Authorization": []any{keySelector("proxy")}},
			}},
		},
	}
	client := testutils.CreateTestServiceMonitorClient(testutils.CreateTestServiceMonitor(testutils.TestNamespace, "monitor", spec))
	references := newServiceMonitorReferences(context.Background(), client)

	for range 2 {
		refs, err := references.get(testutils.TestNamespace)
		if err != nil {
			t.Fatalf("Expected no error, got %v", err)
		}
		slices.Sort(refs.secrets)
		slices.Sort(refs.configMaps)
		if want := []string{"bearer", "cert", "client-secret", "credentials", "password", "proxy", "tls-key", "user"}; !slices.Equal(refs.secrets, want) {
			t.Errorf("Expected Secrets %v, got %v", want, refs.secrets)
		}
		if want := []string{"ca", "client-id"}; !slices.Equal(refs.configMaps, want) {
			t.Errorf("Expected ConfigMaps %v, got %v", want, refs.configMaps)
		}
	}
	if len(client.Actions()) != 1 {
		t.Errorf("Expected the namespace to be listed once, got %v", client.Actions())
	}
}

func TestServiceMonitorReferencesErrors(t *testing.T) {
	gr := core.ServiceMonitorGVR.GroupResource()
	tests := []struct {
		name      string
		err       error
		wantErr   bool
		wantCalls int
	}{
		{name: "CRD not installed is asked once", err: apierrors.NewNotFound(gr, ""), wantCalls: 1},
		{name: "not allowed", err: apierrors.NewForbidden(gr, "", nil), wantCalls: 2},
		{name: "other errors are returned", err: errors.New("unavailable"), wantErr: true, wantCalls: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := testutils.CreateTestServiceMonitorClient()
			client.PrependReactor("list", "servicemonitors", func(k8stesting.Action) (bool, runtime.Object, error) {
				return true, nil, tt.err
			})
			references := newServiceMonitorReferences(context.Background(), client)
			for _, namespace := range []string{"a", "b"} {
				refs, err := references.get(namespace)
				if (err != nil) != tt.wantErr {
					t.Errorf("Expected error %v, got %v", tt.wantErr, err)
				}
				if len(refs.secrets)+len(refs.configMaps) != 0 {
					t.Errorf("Expected no references, got %v", refs)
				}
			}
			if len(client.Actions()) != tt.wantCalls {
				t.Errorf("Expected %d requests, got %v", tt.wantCalls, client.Actions())
			}
		})
	}
}

func TestSecretsAndConfigMapsUsedByServiceMonitor(t *testing.T) {
	spec := map[string]any{"endpoints": []any{map[string]any{
		"basicAuth": map[string]any{"password": keySelector("object")},
		"tlsConfig": map[string]any{"ca": map[string]any{"configMap": keySelector("object")}},
	}}}
	tests := []struct {
		name       string
		namespace  string // of the ServiceMonitor, empty for none
		filterOpts *filters.Options
		used       bool
	}{
		{name: "referenced", namespace: testutils.TestNamespace, filterOpts: &filters.Options{}, used: true},
		{name: "not referenced", filterOpts: &filters.Options{}},
		{name: "referenced in another namespace", namespace: "other", filterOpts: &filters.Options{}},
		{name: "ServiceMonitor does not match the filter", namespace: testutils.TestNamespace, filterOpts: &filters.Options{IncludeLabels: "app=object"}, used: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := testutils.CreateTestServiceMonitorClient()
			if tt.namespace != "" {
				client = testutils.CreateTestServiceMonitorClient(testutils.CreateTestServiceMonitor(tt.namespace, "monitor", spec))
			}
			labels := map[string]string{"app": "object"}
			clientset := fake.NewClientset(
				testutils.CreateTestSecret(testutils.TestNamespace, "object", labels),
				testutils.CreateTestConfigmap(testutils.TestNamespace, "object", labels),
			)
			references := newServiceMonitorReferences(context.Background(), client)

			secrets, err := processNamespaceSecret(clientset, references, testutils.TestNamespace, nil, tt.filterOpts, common.Opts{})
			if err != nil || (len(secrets) == 0) != tt.used {
				t.Errorf("Secret: expected used %v, got %v (error %v)", tt.used, secrets, err)
			}
			configMaps, err := processNamespaceCM(clientset, references, testutils.TestNamespace, tt.filterOpts, common.Opts{})
			if err != nil || (len(configMaps) == 0) != tt.used {
				t.Errorf("ConfigMap: expected used %v, got %v (error %v)", tt.used, configMaps, err)
			}
		})
	}
}
