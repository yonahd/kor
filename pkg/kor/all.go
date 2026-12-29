package kor

import (
	"bytes"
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
	"github.com/yonahd/kor/pkg/utils"
)

var NamespacedFlagUsed bool

type GetUnusedResourceJSONResponse struct {
	ResourceType string              `json:"resourceType"`
	Namespaces   map[string][]string `json:"namespaces"`
}

type ResourceDiff struct {
	resourceType string
	diff         []ResourceInfo
}

func resourceDiffJobPanicHandler(recovered any) {
	fmt.Fprintf(os.Stderr, "Failed to process resource diff job: %v\n", recovered)
}

func getUnusedCMs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	cmDiff, err := processNamespaceCM(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "configmaps", namespace, err)
	}
	namespaceCMDiff := ResourceDiff{
		"ConfigMap",
		cmDiff,
	}
	return namespaceCMDiff
}

func getUnusedSVCs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	svcDiff, err := processNamespaceServices(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "services", namespace, err)
	}
	namespaceSVCDiff := ResourceDiff{
		"Service",
		svcDiff,
	}
	return namespaceSVCDiff
}

func getUnusedSecrets(clientset kubernetes.Interface, namespace string, pvSecrets func() (map[string][]string, error), filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	var secretDiff []ResourceInfo
	refs, err := pvSecrets()
	if err == nil {
		secretDiff, err = processNamespaceSecret(clientset, namespace, refs[namespace], filterOpts, opts)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "secrets", namespace, err)
	}
	namespaceSecretDiff := ResourceDiff{
		"Secret",
		secretDiff,
	}
	return namespaceSecretDiff
}

func getUnusedServiceAccounts(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	saDiff, err := processNamespaceSA(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "serviceaccounts", namespace, err)
	}
	namespaceSADiff := ResourceDiff{
		"ServiceAccount",
		saDiff,
	}
	return namespaceSADiff
}

func getUnusedDeployments(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	deployDiff, err := processNamespaceDeployments(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "deployments", namespace, err)
	}
	namespaceSADiff := ResourceDiff{
		"Deployment",
		deployDiff,
	}
	return namespaceSADiff
}

func getUnusedStatefulSets(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	stsDiff, err := processNamespaceStatefulSets(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "statefulSets", namespace, err)
	}
	namespaceSADiff := ResourceDiff{
		"StatefulSet",
		stsDiff,
	}
	return namespaceSADiff
}

func getUnusedRoles(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	roleDiff, err := processNamespaceRoles(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "roles", namespace, err)
	}
	namespaceSADiff := ResourceDiff{
		"Role",
		roleDiff,
	}
	return namespaceSADiff
}

func getUnusedClusterRoles(clientset kubernetes.Interface, filterOpts *filters.Options) ResourceDiff {
	clusterRoleDiff, err := processClusterRoles(clientset, filterOpts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s: %v\n", "clusterRoles", err)
	}
	aDiff := ResourceDiff{
		"ClusterRole",
		clusterRoleDiff,
	}
	return aDiff
}

func getUnusedClusterRoleBindings(clientset kubernetes.Interface, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	clusterRoleBindingDiff, err := processClusterRoleBindings(clientset, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s: %v\n", "clusterRoleBindings", err)
	}
	aDiff := ResourceDiff{
		"ClusterRoleBinding",
		clusterRoleBindingDiff,
	}
	return aDiff
}

func getUnusedHpas(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	hpaDiff, err := processNamespaceHpas(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "hpas", namespace, err)
	}
	namespaceHpaDiff := ResourceDiff{
		"Hpa",
		hpaDiff,
	}
	return namespaceHpaDiff
}

func getUnusedPvcs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	pvcDiff, err := processNamespacePvcs(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "pvcs", namespace, err)
	}
	namespacePvcDiff := ResourceDiff{
		"Pvc",
		pvcDiff,
	}
	return namespacePvcDiff
}

func getUnusedIngresses(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	ingressDiff, err := processNamespaceIngresses(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "ingresses", namespace, err)
	}
	namespaceIngressDiff := ResourceDiff{
		"Ingress",
		ingressDiff,
	}
	return namespaceIngressDiff
}

func getUnusedPdbs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	pdbDiff, err := processNamespacePdbs(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "pdbs", namespace, err)
	}
	namespacePdbDiff := ResourceDiff{
		"Pdb",
		pdbDiff,
	}
	return namespacePdbDiff
}

func getUnusedCrds(apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, filterOpts *filters.Options) ResourceDiff {
	crdDiff, err := processCrds(apiExtClient, dynamicClient, filterOpts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s: %v\n", "Crds", err)
	}
	allCrdDiff := ResourceDiff{
		"Crd",
		crdDiff,
	}
	return allCrdDiff
}

func getUnusedPvs(clientset kubernetes.Interface, filterOpts *filters.Options) ResourceDiff {
	pvDiff, err := processPvs(clientset, filterOpts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s: %v\n", "Pvs", err)
	}
	allPvDiff := ResourceDiff{
		"Pv",
		pvDiff,
	}
	return allPvDiff
}

func getUnusedPods(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	podDiff, err := processNamespacePods(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "pods", namespace, err)
	}
	namespacePodDiff := ResourceDiff{
		"Pod",
		podDiff,
	}
	return namespacePodDiff
}

func getUnusedJobs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	jobDiff, err := processNamespaceJobs(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "jobs", namespace, err)
	}
	namespaceJobDiff := ResourceDiff{
		"Job",
		jobDiff,
	}
	return namespaceJobDiff
}

func getUnusedReplicaSets(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	replicaSetDiff, err := processNamespaceReplicaSets(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "ReplicaSets", namespace, err)
	}
	namespaceRSDiff := ResourceDiff{
		"ReplicaSet",
		replicaSetDiff,
	}
	return namespaceRSDiff
}

func getUnusedDaemonSets(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	dsDiff, err := processNamespaceDaemonSets(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "DaemonSets", namespace, err)
	}
	namespaceSADiff := ResourceDiff{
		"DaemonSet",
		dsDiff,
	}
	return namespaceSADiff
}

func getUnusedStorageClasses(clientset kubernetes.Interface, filterOpts *filters.Options) ResourceDiff {
	scDiff, err := processStorageClasses(clientset, filterOpts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s: %v\n", "StorageClasses", err)
	}
	allScDiff := ResourceDiff{
		"StorageClass",
		scDiff,
	}
	return allScDiff
}
func getUnusedVolumeAttachments(clientset kubernetes.Interface, filterOpts *filters.Options) ResourceDiff {
	vattsDiff, err := processVolumeAttachments(clientset, filterOpts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s: %v\n", "VolumeAttachments", err)
	}
	allVattsDiff := ResourceDiff{
		"VolumeAttachment",
		vattsDiff,
	}
	return allVattsDiff
}

func getUnusedPriorityClasses(clientset kubernetes.Interface, filterOpts *filters.Options) ResourceDiff {
	pcDiff, err := processPriorityClasses(clientset, filterOpts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s: %v\n", "PriorityClasses", err)
	}
	allPcDiff := ResourceDiff{
		"PriorityClass",
		pcDiff,
	}
	return allPcDiff
}

func getUnusedNodes(clientset kubernetes.Interface, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	nodeDiff, err := processNodes(clientset, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get Nodes: %v\n", err)
	}
	return ResourceDiff{"Node", nodeDiff}
}

func getUnusedNetworkPolicies(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	netpolDiff, err := processNamespaceNetworkPolicies(clientset, namespace, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "NetworkPolicies", namespace, err)
	}
	namespaceNetpolDiff := ResourceDiff{
		"NetworkPolicy",
		netpolDiff,
	}
	return namespaceNetpolDiff
}

func getUnusedRoleBindings(clientset kubernetes.Interface, namespace string, clusterRoleNames func() (sets.Set[string], error), filterOpts *filters.Options, opts common.Opts) ResourceDiff {
	var roleBindingDiff []ResourceInfo
	names, err := clusterRoleNames()
	if err == nil {
		roleBindingDiff, err = processNamespaceRoleBindings(clientset, namespace, names, filterOpts, opts)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to get %s namespace %s: %v\n", "RoleBindings", namespace, err)
	}

	namespaceRoleBindingDiff := ResourceDiff{
		"RoleBinding",
		roleBindingDiff,
	}
	return namespaceRoleBindingDiff
}

func GetUnusedAllNamespaced(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	resources := make(map[string]map[string][]ResourceInfo)
	maxWorkers := utils.MaxParallelWorkers()
	namespaces := filterOpts.Namespaces(clientset)
	pvSecrets := persistentVolumeSecretsOnce(filterOpts.RequestContext(), clientset)
	clusterRoleNames := existingClusterRoleNamesOnce(filterOpts.RequestContext(), clientset)

	// The collectors run in parallel, so letting them delete on their own would
	// open several confirmation prompts at once, all reading the same stdin.
	// Interactive deletion waits for the scan and then goes one resource at a time.
	deleteAfterScan := opts.DeleteFlag && !opts.NoInteractive
	collectOpts := opts
	if deleteAfterScan {
		collectOpts.DeleteFlag = false
	}

	type namespaceResult struct {
		namespace string
		diffs     []ResourceDiff
	}

	namespaceJobs := make([]func() namespaceResult, 0, len(namespaces))
	for _, namespace := range namespaces {
		ns := namespace
		namespaceJobs = append(namespaceJobs, func() namespaceResult {
			resourceDiffs := utils.RunJobs([]func() ResourceDiff{
				func() ResourceDiff { return getUnusedCMs(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedSVCs(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedSecrets(clientset, ns, pvSecrets, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedServiceAccounts(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedDeployments(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedStatefulSets(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedRoles(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedHpas(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedPvcs(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedPods(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedIngresses(clientset, ns, filterOpts, collectOpts) },
				func() ResourceDiff { return getUnusedPdbs(clientset, ns, filterOpts, collectOpts) },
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
		if deleteAfterScan {
			deleteNamespaceDiffs(filterOpts.RequestContext(), clientset, result.namespace, result.diffs, opts)
		}
		switch opts.GroupBy {
		case "namespace":
			resources[result.namespace] = make(map[string][]ResourceInfo)
			for _, diff := range result.diffs {
				resources[result.namespace][diff.resourceType] = diff.diff
			}
		case "resource":
			for _, diff := range result.diffs {
				appendResources(resources, diff.resourceType, result.namespace, diff.diff)
			}
		}
	}

	var outputBuffer bytes.Buffer
	var jsonResponse []byte
	switch outputFormat {
	case "table":
		outputBuffer = FormatOutput(resources, opts)
	case "json", "yaml":
		var err error
		if jsonResponse, err = json.MarshalIndent(resources, "", "  "); err != nil {
			return "", err
		}
	}

	unusedAllNamespaced, err := unusedResourceFormatter(outputFormat, outputBuffer, opts, jsonResponse)
	if err != nil {
		fmt.Printf("err: %v\n", err)
	}

	return unusedAllNamespaced, nil
}

// deleteNamespaceDiffs deletes the resources of one namespace, one kind at a
// time, and replaces each diff with the outcome. Once ctx ends, the remaining
// diffs are left as reported.
func deleteNamespaceDiffs(ctx context.Context, clientset kubernetes.Interface, namespace string, diffs []ResourceDiff, opts common.Opts) {
	for i, diff := range diffs {
		if ctx.Err() != nil {
			return
		}
		if len(diff.diff) == 0 {
			continue
		}
		deleteType, deletable := deleteResourceType(ctx, diff.resourceType)
		if !deletable {
			fmt.Fprintf(os.Stderr, "Deleting %s is not supported, leaving the entries as reported\n", diff.resourceType)
			continue
		}
		var err error
		if diffs[i].diff, err = DeleteResource(ctx, diff.diff, clientset, namespace, deleteType, opts.NoInteractive); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to delete %s %s in namespace %s: %v\n", diff.resourceType, diffs[i].diff, namespace, err)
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
		func() ResourceDiff { return getUnusedCrds(apiExtClient, dynamicClient, filterOpts) },
		func() ResourceDiff { return getUnusedPvs(clientset, filterOpts) },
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
			deleteType, deletable := deleteResourceType(filterOpts.RequestContext(), diff.resourceType)
			if !deletable {
				fmt.Fprintf(os.Stderr, "Deleting %s is not supported, leaving the entries as reported\n", diff.resourceType)
				continue
			}
			var err error
			if resourceDiffs[i].diff, err = DeleteResource(filterOpts.RequestContext(), diff.diff, clientset, "", deleteType, opts.NoInteractive); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to delete %s %s: %v\n", diff.resourceType, resourceDiffs[i].diff, err)
			}
		}
	}
	switch opts.GroupBy {
	case "namespace":
		resources[""] = make(map[string][]ResourceInfo)
		for _, diff := range resourceDiffs {
			resources[""][diff.resourceType] = diff.diff
		}
	case "resource":
		for _, diff := range resourceDiffs {
			appendResources(resources, diff.resourceType, "", diff.diff)
		}

	}

	var outputBuffer bytes.Buffer
	var jsonResponse []byte
	switch outputFormat {
	case "table":
		outputBuffer = FormatOutput(resources, opts)
	case "json", "yaml":
		var err error
		if jsonResponse, err = json.MarshalIndent(resources, "", "  "); err != nil {
			return "", err
		}
	}

	unusedAllNonNamespaced, err := unusedResourceFormatter(outputFormat, outputBuffer, opts, jsonResponse)
	if err != nil {
		fmt.Printf("err: %v\n", err)
	}

	return unusedAllNonNamespaced, nil
}

func GetUnusedAll(filterOpts *filters.Options, clientset kubernetes.Interface, apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, outputFormat string, opts common.Opts) (string, error) {
	if NamespacedFlagUsed {
		if opts.Namespaced {
			return GetUnusedAllNamespaced(filterOpts, clientset, outputFormat, opts)
		}
		return GetUnusedAllNonNamespaced(filterOpts, clientset, apiExtClient, dynamicClient, outputFormat, opts)
	}

	unusedAllNamespaced, err := GetUnusedAllNamespaced(filterOpts, clientset, outputFormat, opts)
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
