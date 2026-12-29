package crds

import (
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
)

// NamespacedCollectors returns a collector for every supported namespaced custom
// resource. To support another one, add it here (and to customResources in
// delete.go to make it deletable).
func NamespacedCollectors(clientset kubernetes.Interface, dynamicClient dynamic.Interface, filterOpts *filters.Options, opts common.Opts) []core.NamespacedCollector {
	services := newServiceLister(filterOpts.RequestContext(), clientset)

	return []core.NamespacedCollector{
		{Kind: "servicemonitor", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedServiceMonitors(dynamicClient, services, namespace, filterOpts, opts)
		}},
	}
}

func getUnusedServiceMonitors(dynamicClient dynamic.Interface, services *serviceLister, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	diff, err := processNamespaceServiceMonitors(dynamicClient, services, namespace, filterOpts, opts)
	return core.NewResourceDiff(serviceMonitorType, "servicemonitors", namespace, diff, err)
}
