package kor

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"

	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
)

// The exporter creates its clients once and reuses them, so when it runs in a
// container with --as every collection cycle must use that identity.
func TestExporterCyclesKeepImpersonatedUser(t *testing.T) {
	t.Cleanup(core.ResetImpersonatedUser)
	t.Cleanup(orphanedResourcesGauge.Reset)

	var mu sync.Mutex
	var users []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		users = append(users, r.Header.Get("Impersonate-User"))
		mu.Unlock()
		kind := "PersistentVolumeClaimList"
		if r.URL.Path == "/api/v1/namespaces/test/pods" {
			kind = "PodList"
		}
		w.Header().Set("Content-Type", "application/json")
		if _, err := fmt.Fprintf(w, `{"apiVersion":"v1","kind":%q,"items":[]}`, kind); err != nil {
			t.Errorf("write response: %v", err)
		}
	}))
	defer server.Close()

	config := clientcmdapi.NewConfig()
	config.Clusters["test"] = &clientcmdapi.Cluster{Server: server.URL}
	config.Contexts["test"] = &clientcmdapi.Context{Cluster: "test"}
	config.CurrentContext = "test"
	path := filepath.Join(t.TempDir(), "kubeconfig")
	if err := clientcmd.WriteToFile(*config, path); err != nil {
		t.Fatal(err)
	}

	core.SetImpersonatedUser("admin")
	clientset := core.GetKubeClient(path)
	filterOpts := &filters.Options{IncludeNamespaces: []string{"test"}, SkipNamespaceValidation: true}
	for cycle := 1; cycle <= 3; cycle++ {
		if err := exportCycle(context.Background(), filterOpts, clientset, nil, nil, "json", common.Opts{GroupBy: "namespace"}, []string{"persistentvolumeclaim"}); err != nil {
			t.Fatalf("cycle %d: %v", cycle, err)
		}
		mu.Lock()
		if len(users) == 0 {
			t.Errorf("cycle %d: no API requests were made", cycle)
		}
		for _, user := range users {
			if user != "admin" {
				t.Errorf("cycle %d: impersonated user = %q, want admin", cycle, user)
			}
		}
		users = nil
		mu.Unlock()
	}
}
