package core

import (
	"fmt"
	"os"

	"k8s.io/apimachinery/pkg/runtime/schema"
)

// ServiceMonitorGVR is the API resource of Prometheus Operator ServiceMonitors.
var ServiceMonitorGVR = schema.GroupVersionResource{
	Group:    "monitoring.coreos.com",
	Version:  "v1",
	Resource: "servicemonitors",
}

// ResourceDiff holds the unused resources found for one resource type.
type ResourceDiff struct {
	ResourceType string
	Diff         []ResourceInfo
}

// NamespacedCollector finds the unused resources of one kind in a namespace.
type NamespacedCollector struct {
	// Kind is the lowercase singular resource name, as reported by discovery.
	Kind    string
	Collect func(namespace string) ResourceDiff
}

// ClusterCollector finds the unused resources of one cluster-scoped kind.
type ClusterCollector struct {
	// Kind is the lowercase singular resource name, as reported by discovery.
	Kind    string
	Collect func() ResourceDiff
}

func ResourceDiffJobPanicHandler(recovered any) {
	fmt.Fprintf(os.Stderr, "Failed to process resource diff job: %v\n", recovered)
}

// NewResourceDiff wraps the result of scanning one resource type, and prints err if
// the scan failed. namespace is empty for cluster-scoped types.
func NewResourceDiff(resourceType, label, namespace string, diff []ResourceInfo, err error) ResourceDiff {
	if err != nil {
		if namespace != "" {
			label += " namespace " + namespace
		}
		fmt.Fprintf(os.Stderr, "Failed to get %s: %v\n", label, err)
	}
	return ResourceDiff{resourceType, diff}
}
