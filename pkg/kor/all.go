package kor

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	apiextensionsclientset "k8s.io/apiextensions-api/pkg/client/clientset/clientset"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/utils"
)

var NamespacedFlagUsed bool

type GetUnusedResourceJSONResponse struct {
	ResourceType string              `json:"resourceType"`
	Namespaces   map[string][]string `json:"namespaces"`
}

type ResourceDiff struct {
	kind kinds.Kind
	diff []ResourceInfo
}

func resourceDiffJobPanicHandler(recovered any) {
	fmt.Fprintf(os.Stderr, "Failed to process resource diff job: %v\n", recovered)
}

// newResourceDiff wraps the result of scanning one resource type, and prints err if
// the scan failed. namespace is empty for cluster-scoped types.
func newResourceDiff(kind kinds.Kind, namespace string, diff []ResourceInfo, err error) ResourceDiff {
	if err != nil {
		label := kind.DisplayPlural()
		if namespace != "" {
			label += " namespace " + namespace
		}
		fmt.Fprintf(os.Stderr, "Failed to get %s: %v\n", label, err)
	}
	return ResourceDiff{kind, diff}
}

func getUnusedConfigMaps(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	diff, err := processNamespaceConfigMaps(clientset, namespace, filterOpts, opts)
	return newResourceDiff(kinds.ConfigMap, namespace, diff, err)
}

func getUnusedServices(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	diff, err := processNamespaceServices(clientset, namespace, filterOpts, opts)
	return newResourceDiff(kinds.Service, namespace, diff, err)
}

func getUnusedSecrets(clientset kubernetes.Interface, namespace string, pvSecrets func() (map[string][]string, error), filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	var secretDiff []ResourceInfo
	refs, err := pvSecrets()
	if err == nil {
		secretDiff, err = processNamespaceSecret(clientset, namespace, refs[namespace], filterOpts, opts)
	}
	return newResourceDiff(kinds.Secret, namespace, secretDiff, err)
}

func getUnusedServiceAccounts(clientset kubernetes.Interface, namespace string, boundServiceAccounts func() (map[string][]string, error), filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	bound, err := boundServiceAccounts()
	if err != nil {
		return newResourceDiff(kinds.ServiceAccount, namespace, nil, err)
	}
	diff, err := processNamespaceServiceAccounts(clientset, namespace, bound[namespace], filterOpts, opts)
	return newResourceDiff(kinds.ServiceAccount, namespace, diff, err)
}

func getUnusedDeployments(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	diff, err := processNamespaceDeployments(clientset, namespace, filterOpts, opts)
	return newResourceDiff(kinds.Deployment, namespace, diff, err)
}

func getUnusedStatefulSets(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	diff, err := processNamespaceStatefulSets(clientset, namespace, filterOpts, opts)
	return newResourceDiff(kinds.StatefulSet, namespace, diff, err)
}

func getUnusedRoles(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	diff, err := processNamespaceRoles(clientset, namespace, filterOpts, opts)
	return newResourceDiff(kinds.Role, namespace, diff, err)
}

func getUnusedClusterRoles(clientset kubernetes.Interface, filterOpts *filters.Options) ResourceDiff {
	diff, err := processClusterRoles(clientset, filterOpts)
	return newResourceDiff(kinds.ClusterRole, "", diff, err)
}

func getUnusedClusterRoleBindings(clientset kubernetes.Interface, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	diff, err := processClusterRoleBindings(clientset, filterOpts, opts)
	return newResourceDiff(kinds.ClusterRoleBinding, "", diff, err)
}

func getUnusedHPAs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	diff, err := processNamespaceHPAs(clientset, namespace, filterOpts, opts)
	return newResourceDiff(kinds.HorizontalPodAutoscaler, namespace, diff, err)
}

func getUnusedVPAs(clientset kubernetes.Interface, dynamicClient dynamic.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	diff, err := processNamespaceVPAs(clientset, dynamicClient, namespace, filterOpts, opts)
	return newResourceDiff(kinds.VerticalPodAutoscaler, namespace, diff, err)
}

func getUnusedPVCs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	diff, err := processNamespacePVCs(clientset, namespace, filterOpts, opts)
	return newResourceDiff(kinds.PersistentVolumeClaim, namespace, diff, err)
}

func getUnusedIngresses(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	diff, err := processNamespaceIngresses(clientset, namespace, filterOpts, opts)
	return newResourceDiff(kinds.Ingress, namespace, diff, err)
}

func getUnusedPDBs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	diff, err := processNamespacePDBs(clientset, namespace, filterOpts, opts)
	return newResourceDiff(kinds.PodDisruptionBudget, namespace, diff, err)
}

func getUnusedCRDs(apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, filterOpts *filters.Options) ResourceDiff {
	diff, err := processCRDs(apiExtClient, dynamicClient, filterOpts)
	return newResourceDiff(kinds.CustomResourceDefinition, "", diff, err)
}

func getUnusedPVs(clientset kubernetes.Interface, filterOpts *filters.Options) ResourceDiff {
	diff, err := processPVs(clientset, filterOpts)
	return newResourceDiff(kinds.PersistentVolume, "", diff, err)
}

func getUnusedPods(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	diff, err := processNamespacePods(clientset, namespace, filterOpts, opts)
	return newResourceDiff(kinds.Pod, namespace, diff, err)
}

func getUnusedJobs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	diff, err := processNamespaceJobs(clientset, namespace, filterOpts, opts)
	return newResourceDiff(kinds.Job, namespace, diff, err)
}

func getUnusedReplicaSets(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	diff, err := processNamespaceReplicaSets(clientset, namespace, filterOpts, opts)
	return newResourceDiff(kinds.ReplicaSet, namespace, diff, err)
}

func getUnusedDaemonSets(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	diff, err := processNamespaceDaemonSets(clientset, namespace, filterOpts, opts)
	return newResourceDiff(kinds.DaemonSet, namespace, diff, err)
}

func getUnusedStorageClasses(clientset kubernetes.Interface, filterOpts *filters.Options) ResourceDiff {
	diff, err := processStorageClasses(clientset, filterOpts)
	return newResourceDiff(kinds.StorageClass, "", diff, err)
}
func getUnusedVolumeAttachments(clientset kubernetes.Interface, filterOpts *filters.Options) ResourceDiff {
	diff, err := processVolumeAttachments(clientset, filterOpts)
	return newResourceDiff(kinds.VolumeAttachment, "", diff, err)
}

func getUnusedPriorityClasses(clientset kubernetes.Interface, filterOpts *filters.Options) ResourceDiff {
	diff, err := processPriorityClasses(clientset, filterOpts)
	return newResourceDiff(kinds.PriorityClass, "", diff, err)
}

func getUnusedNodes(clientset kubernetes.Interface, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	diff, err := processNodes(clientset, filterOpts, opts)
	return newResourceDiff(kinds.Node, "", diff, err)
}

func getUnusedNetworkPolicies(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	diff, err := processNamespaceNetworkPolicies(clientset, namespace, filterOpts, opts)
	return newResourceDiff(kinds.NetworkPolicy, namespace, diff, err)
}

func getUnusedRoleBindings(clientset kubernetes.Interface, namespace string, clusterRoleNames func() (sets.Set[string], error), filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	var roleBindingDiff []ResourceInfo
	names, err := clusterRoleNames()
	if err == nil {
		roleBindingDiff, err = processNamespaceRoleBindings(clientset, namespace, names, filterOpts, opts)
	}
	return newResourceDiff(kinds.RoleBinding, namespace, roleBindingDiff, err)
}

func GetUnusedAllNamespaced(filterOpts *filters.Options, clientset kubernetes.Interface, dynamicClient dynamic.Interface, outputFormat string, opts common.Opts) (string, error) {
	resources := make(map[string]map[string][]ResourceInfo)
	vpaSupported := isVpaSupported(clientset)
	maxWorkers := utils.MaxParallelWorkers()
	namespaces := filterOpts.Namespaces(clientset)
	pvSecrets := persistentVolumeSecretsOnce(filterOpts.RequestContext(), clientset)
	boundServiceAccounts := boundServiceAccountsOnce(filterOpts.RequestContext(), clientset)
	clusterRoleNames := existingClusterRoleNamesOnce(filterOpts.RequestContext(), clientset)

	// The collectors run in parallel, so letting them delete on their own would
	// open several confirmation prompts at once, all reading the same stdin. It
	// would also remove workloads, such as a StatefulSet without replicas, while
	// other collectors still look for the resources they use. Deletion waits for
	// the scan and then goes one resource at a time.
	collectOpts := opts
	collectOpts.DeleteFlag = false

	type namespaceResult struct {
		namespace string
		diffs     []ResourceDiff
	}

	namespaceJobs := make([]func() namespaceResult, 0, len(namespaces))
	for _, namespace := range namespaces {
		ns := namespace
		namespaceJobs = append(namespaceJobs, func() namespaceResult {
			resourceDiffs := utils.RunJobs([]func() ResourceDiff{
				func() ResourceDiff { return getUnusedConfigMaps(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedServices(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedSecrets(clientset, ns, pvSecrets, filterOpts, collectOpts) },
				func() ResourceDiff {
					return getUnusedServiceAccounts(clientset, ns, boundServiceAccounts, filterOpts, collectOpts)
				},
				func() ResourceDiff { return getUnusedDeployments(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedStatefulSets(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedRoles(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedHPAs(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff {
					if !vpaSupported {
						return ResourceDiff{}
					}
					return getUnusedVPAs(clientset, dynamicClient, ns, filterOpts, collectOpts)
				},
				func() ResourceDiff { return getUnusedPVCs(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedPods(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedIngresses(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedPDBs(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedJobs(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedReplicaSets(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedDaemonSets(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedNetworkPolicies(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff {
					return getUnusedRoleBindings(clientset, ns, clusterRoleNames, filterOpts, collectOpts)
				},
			}, maxWorkers, resourceDiffJobPanicHandler)
			return namespaceResult{namespace: ns, diffs: resourceDiffs}
		})
	}

	namespaceResults := utils.RunJobs(namespaceJobs, maxWorkers, resourceDiffJobPanicHandler)
	for _, result := range namespaceResults {
		if opts.DeleteFlag {
			deleteNamespaceDiffs(filterOpts.RequestContext(), clientset, dynamicClient, result.namespace, result.diffs, opts)
		}
		switch opts.GroupBy {
		case "namespace":
			resources[result.namespace] = make(map[string][]ResourceInfo)
			for _, diff := range result.diffs {
				resources[result.namespace][diff.kind.ResultName()] = diff.diff
			}
		case "resource":
			for _, diff := range result.diffs {
				appendResources(resources, diff.kind.ResultName(), result.namespace, diff.diff)
			}
		}
	}

	return formatResources(resources, outputFormat, opts)
}

// deleteNamespaceDiffs deletes the resources of one namespace, one kind at a
// time, and replaces each diff with the outcome. Once ctx ends, the remaining
// diffs are left as reported.
func deleteNamespaceDiffs(ctx context.Context, clientset kubernetes.Interface, dynamicClient dynamic.Interface, namespace string, diffs []ResourceDiff, opts common.Opts) {
	for i, diff := range diffs {
		if ctx.Err() != nil {
			return
		}
		if len(diff.diff) == 0 {
			diffs[i].diff = []ResourceInfo{} // [] instead of null in JSON
			continue
		}
		var err error
		if diff.kind == kinds.VerticalPodAutoscaler {
			if diffs[i].diff, err = DeleteDynamicResource(ctx, diff.diff, dynamicClient, namespace, VpaGVR, opts.NoInteractive); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to delete %s %s in namespace %s: %v\n", diff.kind.DisplayName(), diffs[i].diff, namespace, err)
			}
			continue
		}
		if !canDelete(ctx, diff.kind) {
			fmt.Fprintf(os.Stderr, "Deleting %s is not supported, leaving the entries as reported\n", diff.kind.DisplayName())
			continue
		}
		if diffs[i].diff, err = DeleteResource(ctx, diff.diff, clientset, namespace, diff.kind, opts.NoInteractive); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to delete %s %s in namespace %s: %v\n", diff.kind.DisplayName(), diffs[i].diff, namespace, err)
		}
	}
}

func GetUnusedAllNonNamespaced(filterOpts *filters.Options, clientset kubernetes.Interface, apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, outputFormat string, opts common.Opts) (string, error) {
	resources := make(map[string]map[string][]ResourceInfo)

	// The results are deleted one kind at a time below, so keep the collectors
	// from deleting on their own.
	collectOpts := opts
	collectOpts.DeleteFlag = false

	resourceDiffs := utils.RunJobs([]func() ResourceDiff{
		func() ResourceDiff { return getUnusedCRDs(apiExtClient, dynamicClient, filterOpts) },
		func() ResourceDiff { return getUnusedPVs(clientset, filterOpts) },
		func() ResourceDiff { return getUnusedClusterRoles(clientset, filterOpts) },
		func() ResourceDiff { return getUnusedClusterRoleBindings(clientset, filterOpts, collectOpts) },
		func() ResourceDiff { return getUnusedStorageClasses(clientset, filterOpts) },
		func() ResourceDiff { return getUnusedVolumeAttachments(clientset, filterOpts) },
		func() ResourceDiff { return getUnusedPriorityClasses(clientset, filterOpts) },
		func() ResourceDiff { return getUnusedNodes(clientset, filterOpts, collectOpts) },
	}, utils.MaxParallelWorkers(), resourceDiffJobPanicHandler)
	if opts.DeleteFlag {
		for i, diff := range resourceDiffs {
			if len(diff.diff) == 0 {
				continue
			}
			if !canDelete(filterOpts.RequestContext(), diff.kind) {
				fmt.Fprintf(os.Stderr, "Deleting %s is not supported, leaving the entries as reported\n", diff.kind.DisplayName())
				continue
			}
			var err error
			if resourceDiffs[i].diff, err = DeleteResource(filterOpts.RequestContext(), diff.diff, clientset, "", diff.kind, opts.NoInteractive); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to delete %s %s: %v\n", diff.kind.DisplayName(), resourceDiffs[i].diff, err)
			}
		}
	}
	switch opts.GroupBy {
	case "namespace":
		resources[""] = make(map[string][]ResourceInfo)
		for _, diff := range resourceDiffs {
			resources[""][diff.kind.ResultName()] = diff.diff
		}
	case "resource":
		for _, diff := range resourceDiffs {
			appendResources(resources, diff.kind.ResultName(), "", diff.diff)
		}

	}

	return formatResources(resources, outputFormat, opts)
}

func GetUnusedAll(filterOpts *filters.Options, clientset kubernetes.Interface, apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, outputFormat string, opts common.Opts) (string, error) {
	if NamespacedFlagUsed {
		if opts.Namespaced {
			return GetUnusedAllNamespaced(filterOpts, clientset, dynamicClient, outputFormat, opts)
		}
		return GetUnusedAllNonNamespaced(filterOpts, clientset, apiExtClient, dynamicClient, outputFormat, opts)
	}

	unusedAllNamespaced, err := GetUnusedAllNamespaced(filterOpts, clientset, dynamicClient, outputFormat, opts)
	if err != nil {
		fmt.Printf("err: %v\n", err)
	}

	// Skip getting non-namespaced resources if --include-namespaces flag is used
	if len(filterOpts.IncludeNamespaces) > 0 {
		return unusedAllNamespaced, nil
	}

	unusedAllNonNamespaced, err := GetUnusedAllNonNamespaced(filterOpts, clientset, apiExtClient, dynamicClient, outputFormat, opts)
	if err != nil {
		fmt.Printf("err: %v\n", err)
	}

	unusedAll := make(map[string]interface{})

	if outputFormat != "json" {
		unusedAll := unusedAllNamespaced + unusedAllNonNamespaced

		return unusedAll, nil
	} else {
		var namespacedResourceMap, nonNamespacedResourceMap map[string]interface{}

		if err := json.Unmarshal([]byte(unusedAllNamespaced), &namespacedResourceMap); err != nil {
			return "", err
		}
		if err := json.Unmarshal([]byte(unusedAllNonNamespaced), &nonNamespacedResourceMap); err != nil {
			return "", err
		}

		for k, v := range namespacedResourceMap {
			unusedAll[k] = v
		}
		for k, v := range nonNamespacedResourceMap {
			unusedAll[k] = v
		}

		jsonResponse, err := json.MarshalIndent(unusedAll, "", "  ")
		if err != nil {
			return "", err
		}

		return string(jsonResponse), nil
	}
}

func SetNamespacedFlagState(isFlagUsed bool) {
	NamespacedFlagUsed = isFlagUsed
}
