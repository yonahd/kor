package resources

import (
	"context"
	"fmt"
	"os"
	"sync"
	"sync/atomic"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/dynamic"

	"github.com/yonahd/kor/pkg/core"
)

// objectReferences holds the names of the objects referenced from one namespace.
type objectReferences struct {
	secrets    []string
	configMaps []string
}

// serviceMonitorReferences finds the Secrets and ConfigMaps that ServiceMonitors
// use for scraping, such as basicAuth or tlsConfig. The Prometheus Operator reads
// them itself, so no Pod refers to them. They count as used with or without
// --include-crds, which only decides what is reported.
//
// Each namespace is listed at most once, as Secrets and ConfigMaps both need it.
type serviceMonitorReferences struct {
	ctx           context.Context
	dynamicClient dynamic.Interface
	notInstalled  atomic.Bool
	warnOnce      sync.Once
	mu            sync.Mutex
	byNamespace   map[string]func() (objectReferences, error)
}

func newServiceMonitorReferences(ctx context.Context, dynamicClient dynamic.Interface) *serviceMonitorReferences {
	return &serviceMonitorReferences{ctx: ctx, dynamicClient: dynamicClient, byNamespace: make(map[string]func() (objectReferences, error))}
}

func (r *serviceMonitorReferences) get(namespace string) (objectReferences, error) {
	r.mu.Lock()
	retrieve, ok := r.byNamespace[namespace]
	if !ok {
		retrieve = sync.OnceValues(func() (objectReferences, error) { return r.retrieve(namespace) })
		r.byNamespace[namespace] = retrieve
	}
	r.mu.Unlock()
	return retrieve()
}

func (r *serviceMonitorReferences) retrieve(namespace string) (objectReferences, error) {
	var refs objectReferences
	if r.notInstalled.Load() {
		return refs, nil
	}

	monitors, err := r.dynamicClient.Resource(core.ServiceMonitorGVR).Namespace(namespace).List(r.ctx, metav1.ListOptions{})
	switch {
	case apierrors.IsNotFound(err):
		// The CRD is not installed, so there is nothing to find in any namespace
		r.notInstalled.Store(true)
		return refs, nil
	case apierrors.IsForbidden(err):
		// The API server checks permissions before it checks whether the type
		// exists, so this is also the answer without the CRD. Only warn if it is
		// known to be installed.
		if _, installed := core.ResourceKindList["servicemonitor"]; installed {
			r.warnOnce.Do(func() {
				fmt.Fprintf(os.Stderr, "Warning: Secrets and ConfigMaps used only by ServiceMonitors may be reported as unused: %v\n", err)
			})
		}
		return refs, nil
	case err != nil:
		return refs, fmt.Errorf("failed to list ServiceMonitors: %w", err)
	}

	for _, monitor := range monitors.Items {
		if endpoints, found, err := unstructured.NestedFieldNoCopy(monitor.Object, "spec", "endpoints"); found && err == nil {
			refs.add("endpoints", endpoints)
		}
	}
	return refs, nil
}

// add collects the key selectors ({name, key}) anywhere in value. All of them refer
// to a Secret, except the ones in a field named configMap.
func (r *objectReferences) add(field string, value any) {
	switch value := value.(type) {
	case []any:
		for _, item := range value {
			r.add(field, item)
		}
	case map[string]any:
		name, hasName := value["name"].(string)
		_, hasKey := value["key"].(string)
		if hasName && hasKey {
			if field == "configMap" {
				r.configMaps = append(r.configMaps, name)
			} else {
				r.secrets = append(r.secrets, name)
			}
			return
		}
		for key, item := range value {
			r.add(key, item)
		}
	}
}
