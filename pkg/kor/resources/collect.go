package resources

import (
	apiextensionsclientset "k8s.io/apiextensions-api/pkg/client/clientset/clientset"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
)

// NamespacedCollectors returns a collector for every supported built-in
// namespaced resource. Lookups shared between namespaces are done once per call.
func NamespacedCollectors(clientset kubernetes.Interface, dynamicClient dynamic.Interface, filterOpts *filters.Options, opts common.Opts) []core.NamespacedCollector {
	pvSecrets := persistentVolumeSecretsOnce(filterOpts.RequestContext(), clientset)
	monitorRefs := newServiceMonitorReferences(filterOpts.RequestContext(), dynamicClient)
	clusterRoleNames := existingClusterRoleNamesOnce(filterOpts.RequestContext(), clientset)

	return []core.NamespacedCollector{
		{Kind: "configmap", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedCMs(clientset, monitorRefs, namespace, filterOpts, opts)
		}},
		{Kind: "service", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedSVCs(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "secret", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedSecrets(clientset, monitorRefs, namespace, pvSecrets, filterOpts, opts)
		}},
		{Kind: "serviceaccount", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedServiceAccounts(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "deployment", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedDeployments(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "statefulset", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedStatefulSets(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "role", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedRoles(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "horizontalpodautoscaler", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedHpas(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "persistentvolumeclaim", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedPvcs(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "pod", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedPods(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "ingress", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedIngresses(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "poddisruptionbudget", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedPdbs(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "job", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedJobs(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "replicaset", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedReplicaSets(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "daemonset", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedDaemonSets(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "networkpolicy", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedNetworkPolicies(clientset, namespace, filterOpts, opts)
		}},
		{Kind: "rolebinding", Collect: func(namespace string) core.ResourceDiff {
			return getUnusedRoleBindings(clientset, namespace, clusterRoleNames, filterOpts, opts)
		}},
	}
}

// ClusterCollectors returns a collector for every supported built-in
// cluster-scoped resource.
func ClusterCollectors(clientset kubernetes.Interface, apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, filterOpts *filters.Options, opts common.Opts) []core.ClusterCollector {
	return []core.ClusterCollector{
		{Kind: "customresourcedefinition", Collect: func() core.ResourceDiff {
			return getUnusedCrds(apiExtClient, dynamicClient, filterOpts)
		}},
		{Kind: "persistentvolume", Collect: func() core.ResourceDiff {
			return getUnusedPvs(clientset, filterOpts)
		}},
		{Kind: "clusterrole", Collect: func() core.ResourceDiff {
			return getUnusedClusterRoles(clientset, filterOpts)
		}},
		{Kind: "clusterrolebinding", Collect: func() core.ResourceDiff {
			return getUnusedClusterRoleBindings(clientset, filterOpts, opts)
		}},
		{Kind: "storageclass", Collect: func() core.ResourceDiff {
			return getUnusedStorageClasses(clientset, filterOpts)
		}},
		{Kind: "volumeattachment", Collect: func() core.ResourceDiff {
			return getUnusedVolumeAttachments(clientset, filterOpts)
		}},
		{Kind: "priorityclass", Collect: func() core.ResourceDiff {
			return getUnusedPriorityClasses(clientset, filterOpts)
		}},
		{Kind: "node", Collect: func() core.ResourceDiff {
			return getUnusedNodes(clientset, filterOpts, opts)
		}},
	}
}

func getUnusedCMs(clientset kubernetes.Interface, monitorRefs *serviceMonitorReferences, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	diff, err := processNamespaceCM(clientset, monitorRefs, namespace, filterOpts, opts)
	return core.NewResourceDiff("ConfigMap", "configmaps", namespace, diff, err)
}

func getUnusedSVCs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	diff, err := processNamespaceServices(clientset, namespace, filterOpts, opts)
	return core.NewResourceDiff("Service", "services", namespace, diff, err)
}

func getUnusedSecrets(clientset kubernetes.Interface, monitorRefs *serviceMonitorReferences, namespace string, pvSecrets func() (map[string][]string, error), filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	var secretDiff []core.ResourceInfo
	refs, err := pvSecrets()
	if err == nil {
		secretDiff, err = processNamespaceSecret(clientset, monitorRefs, namespace, refs[namespace], filterOpts, opts)
	}
	return core.NewResourceDiff("Secret", "secrets", namespace, secretDiff, err)
}

func getUnusedServiceAccounts(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	diff, err := processNamespaceSA(clientset, namespace, filterOpts, opts)
	return core.NewResourceDiff("ServiceAccount", "serviceaccounts", namespace, diff, err)
}

func getUnusedDeployments(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	diff, err := processNamespaceDeployments(clientset, namespace, filterOpts, opts)
	return core.NewResourceDiff("Deployment", "deployments", namespace, diff, err)
}

func getUnusedStatefulSets(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	diff, err := processNamespaceStatefulSets(clientset, namespace, filterOpts, opts)
	return core.NewResourceDiff("StatefulSet", "statefulSets", namespace, diff, err)
}

func getUnusedRoles(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	diff, err := processNamespaceRoles(clientset, namespace, filterOpts, opts)
	return core.NewResourceDiff("Role", "roles", namespace, diff, err)
}

func getUnusedClusterRoles(clientset kubernetes.Interface, filterOpts *filters.Options) core.ResourceDiff {
	diff, err := processClusterRoles(clientset, filterOpts)
	return core.NewResourceDiff("ClusterRole", "clusterRoles", "", diff, err)
}

func getUnusedClusterRoleBindings(clientset kubernetes.Interface, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	diff, err := processClusterRoleBindings(clientset, filterOpts, opts)
	return core.NewResourceDiff("ClusterRoleBinding", "clusterRoleBindings", "", diff, err)
}

func getUnusedHpas(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	diff, err := processNamespaceHpas(clientset, namespace, filterOpts, opts)
	return core.NewResourceDiff("Hpa", "hpas", namespace, diff, err)
}

func getUnusedPvcs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	diff, err := processNamespacePvcs(clientset, namespace, filterOpts, opts)
	return core.NewResourceDiff("Pvc", "pvcs", namespace, diff, err)
}

func getUnusedIngresses(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	diff, err := processNamespaceIngresses(clientset, namespace, filterOpts, opts)
	return core.NewResourceDiff("Ingress", "ingresses", namespace, diff, err)
}

func getUnusedPdbs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	diff, err := processNamespacePdbs(clientset, namespace, filterOpts, opts)
	return core.NewResourceDiff("Pdb", "pdbs", namespace, diff, err)
}

func getUnusedCrds(apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, filterOpts *filters.Options) core.ResourceDiff {
	diff, err := processCrds(apiExtClient, dynamicClient, filterOpts)
	return core.NewResourceDiff("Crd", "Crds", "", diff, err)
}

func getUnusedPvs(clientset kubernetes.Interface, filterOpts *filters.Options) core.ResourceDiff {
	diff, err := processPvs(clientset, filterOpts)
	return core.NewResourceDiff("Pv", "Pvs", "", diff, err)
}

func getUnusedPods(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	diff, err := processNamespacePods(clientset, namespace, filterOpts, opts)
	return core.NewResourceDiff("Pod", "pods", namespace, diff, err)
}

func getUnusedJobs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	diff, err := processNamespaceJobs(clientset, namespace, filterOpts, opts)
	return core.NewResourceDiff("Job", "jobs", namespace, diff, err)
}

func getUnusedReplicaSets(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	diff, err := processNamespaceReplicaSets(clientset, namespace, filterOpts, opts)
	return core.NewResourceDiff("ReplicaSet", "ReplicaSets", namespace, diff, err)
}

func getUnusedDaemonSets(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	diff, err := processNamespaceDaemonSets(clientset, namespace, filterOpts, opts)
	return core.NewResourceDiff("DaemonSet", "DaemonSets", namespace, diff, err)
}

func getUnusedStorageClasses(clientset kubernetes.Interface, filterOpts *filters.Options) core.ResourceDiff {
	diff, err := processStorageClasses(clientset, filterOpts)
	return core.NewResourceDiff("StorageClass", "StorageClasses", "", diff, err)
}

func getUnusedVolumeAttachments(clientset kubernetes.Interface, filterOpts *filters.Options) core.ResourceDiff {
	diff, err := processVolumeAttachments(clientset, filterOpts)
	return core.NewResourceDiff("VolumeAttachment", "VolumeAttachments", "", diff, err)
}

func getUnusedPriorityClasses(clientset kubernetes.Interface, filterOpts *filters.Options) core.ResourceDiff {
	diff, err := processPriorityClasses(clientset, filterOpts)
	return core.NewResourceDiff("PriorityClass", "PriorityClasses", "", diff, err)
}

func getUnusedNodes(clientset kubernetes.Interface, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	diff, err := processNodes(clientset, filterOpts, opts)
	return core.NewResourceDiff("Node", "Nodes", "", diff, err)
}

func getUnusedNetworkPolicies(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	diff, err := processNamespaceNetworkPolicies(clientset, namespace, filterOpts, opts)
	return core.NewResourceDiff("NetworkPolicy", "NetworkPolicies", namespace, diff, err)
}

func getUnusedRoleBindings(clientset kubernetes.Interface, namespace string, clusterRoleNames func() (sets.Set[string], error), filterOpts *filters.Options, opts common.Opts) core.ResourceDiff {
	var roleBindingDiff []core.ResourceInfo
	names, err := clusterRoleNames()
	if err == nil {
		roleBindingDiff, err = processNamespaceRoleBindings(clientset, namespace, names, filterOpts, opts)
	}
	return core.NewResourceDiff("RoleBinding", "RoleBindings", namespace, roleBindingDiff, err)
}
