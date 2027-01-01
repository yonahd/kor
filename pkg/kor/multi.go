package kor

import (
	"context"
	"fmt"
	"os"
	"strings"

	apiextensionsclientset "k8s.io/apiextensions-api/pkg/client/clientset/clientset"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/utils"
)

func retrieveResourceDiffs(resourceList []string, diffRetriever func(resource string) ResourceDiff) []ResourceDiff {
	resourceJobs := make([]func() ResourceDiff, 0, len(resourceList))
	for _, resource := range resourceList {
		resourceName := resource
		resourceJobs = append(resourceJobs, func() ResourceDiff {
			return diffRetriever(resourceName)
		})
	}

	return utils.RunJobs(resourceJobs, utils.MaxParallelWorkers(), resourceDiffJobPanicHandler)
}

func getCanonicalResourceType(resourceName string) string {
	resourceName = strings.ToLower(resourceName)

	// metrics.k8s.io also serves "nodes", without a singular name.
	if resourceName == "nodes" {
		return kinds.Node.CommandName()
	}

	if _, exists := ResourceKindList[resourceName]; exists {
		return resourceName
	}

	for singular, resourceKind := range ResourceKindList {
		if resourceKind.Plural == resourceName {
			return singular
		}
		for _, shortName := range resourceKind.ShortNames {
			if shortName == resourceName {
				return singular
			}
		}
	}

	return resourceName
}

func retrieveNoNamespaceDiff(clientset kubernetes.Interface, apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, resourceList []string, filterOpts *filters.Options, opts common.Opts) ([]ResourceDiff, []string) {
	var noNamespaceJobs []func() ResourceDiff
	markedForRemoval := make([]bool, len(resourceList))
	updatedResourceList := resourceList

	for counter, resource := range resourceList {
		kind, _ := kinds.FromCommandName(getCanonicalResourceType(resource))
		switch kind {
		case kinds.CustomResourceDefinition:
			noNamespaceJobs = append(noNamespaceJobs, func() ResourceDiff {
				return getUnusedCRDs(apiExtClient, dynamicClient, filterOpts)
			})
			markedForRemoval[counter] = true
		case kinds.PersistentVolume:
			noNamespaceJobs = append(noNamespaceJobs, func() ResourceDiff {
				return getUnusedPVs(clientset, filterOpts)
			})
			markedForRemoval[counter] = true
		case kinds.ClusterRole:
			noNamespaceJobs = append(noNamespaceJobs, func() ResourceDiff {
				return getUnusedClusterRoles(clientset, filterOpts)
			})
			markedForRemoval[counter] = true
		case kinds.ClusterRoleBinding:
			noNamespaceJobs = append(noNamespaceJobs, func() ResourceDiff {
				return getUnusedClusterRoleBindings(clientset, filterOpts, opts)
			})
			markedForRemoval[counter] = true
		case kinds.StorageClass:
			noNamespaceJobs = append(noNamespaceJobs, func() ResourceDiff {
				return getUnusedStorageClasses(clientset, filterOpts)
			})
			markedForRemoval[counter] = true
		case kinds.VolumeAttachment:
			noNamespaceJobs = append(noNamespaceJobs, func() ResourceDiff {
				return getUnusedVolumeAttachments(clientset, filterOpts)
			})
			markedForRemoval[counter] = true
		case kinds.PriorityClass:
			noNamespaceJobs = append(noNamespaceJobs, func() ResourceDiff {
				return getUnusedPriorityClasses(clientset, filterOpts)
			})
			markedForRemoval[counter] = true
		case kinds.Node:
			noNamespaceJobs = append(noNamespaceJobs, func() ResourceDiff {
				return getUnusedNodes(clientset, filterOpts, opts)
			})
			markedForRemoval[counter] = true
		}
	}

	noNamespaceDiff := utils.RunJobs(noNamespaceJobs, utils.MaxParallelWorkers(), resourceDiffJobPanicHandler)

	// Remove elements marked for removal
	var clearedResourceList []string
	for i, marked := range markedForRemoval {
		if !marked {
			clearedResourceList = append(clearedResourceList, updatedResourceList[i])
		}
	}

	return noNamespaceDiff, clearedResourceList
}

func retrieveNamespaceDiffs(clientset kubernetes.Interface, dynamicClient dynamic.Interface, namespace string, resourceList []string, pvSecrets, boundServiceAccounts func() (map[string][]string, error), clusterRoleNames func() (sets.Set[string], error), filterOpts *filters.Options, opts common.Opts) []ResourceDiff {
	vpaSupported := isVpaSupported(clientset)
	return retrieveResourceDiffs(resourceList, func(resource string) ResourceDiff {
		kind, _ := kinds.FromCommandName(getCanonicalResourceType(resource))
		switch kind {
		case kinds.ConfigMap:
			return getUnusedConfigMaps(clientset, namespace, filterOpts, opts)
		case kinds.Service:
			return getUnusedServices(clientset, namespace, filterOpts, opts)
		case kinds.Secret:
			return getUnusedSecrets(clientset, namespace, pvSecrets, filterOpts, opts)
		case kinds.ServiceAccount:
			return getUnusedServiceAccounts(clientset, namespace, boundServiceAccounts, filterOpts, opts)
		case kinds.Deployment:
			return getUnusedDeployments(clientset, namespace, filterOpts, opts)
		case kinds.StatefulSet:
			return getUnusedStatefulSets(clientset, namespace, filterOpts, opts)
		case kinds.Role:
			return getUnusedRoles(clientset, namespace, filterOpts, opts)
		case kinds.HorizontalPodAutoscaler:
			return getUnusedHPAs(clientset, namespace, filterOpts, opts)
		case kinds.VerticalPodAutoscaler:
			if !vpaSupported {
				return ResourceDiff{}
			}
			return getUnusedVPAs(clientset, dynamicClient, namespace, filterOpts, opts)
		case kinds.PersistentVolumeClaim:
			return getUnusedPVCs(clientset, namespace, filterOpts, opts)
		case kinds.Ingress:
			return getUnusedIngresses(clientset, namespace, filterOpts, opts)
		case kinds.PodDisruptionBudget:
			return getUnusedPDBs(clientset, namespace, filterOpts, opts)
		case kinds.Pod:
			return getUnusedPods(clientset, namespace, filterOpts, opts)
		case kinds.Job:
			return getUnusedJobs(clientset, namespace, filterOpts, opts)
		case kinds.ReplicaSet:
			return getUnusedReplicaSets(clientset, namespace, filterOpts, opts)
		case kinds.DaemonSet:
			return getUnusedDaemonSets(clientset, namespace, filterOpts, opts)
		case kinds.NetworkPolicy:
			return getUnusedNetworkPolicies(clientset, namespace, filterOpts, opts)
		case kinds.RoleBinding:
			return getUnusedRoleBindings(clientset, namespace, clusterRoleNames, filterOpts, opts)
		default:
			fmt.Printf("resource type %q is not supported\n", resource)
			return ResourceDiff{}
		}
	})
}

// canDelete reports whether DeleteResource supports the kind.
func canDelete(ctx context.Context, kind kinds.Kind) bool {
	_, deletable := DeleteResourceCmd(ctx)[kind]
	return deletable
}

// uniqueResourceKinds drops requested kinds that name the same resource as an
// earlier one (for example "cm,configmaps"), so each kind is collected and
// deleted once.
func uniqueResourceKinds(resourceList []string) []string {
	seen := make(map[string]bool, len(resourceList))
	unique := make([]string, 0, len(resourceList))
	for _, resource := range resourceList {
		canonicalType := getCanonicalResourceType(resource)
		if seen[canonicalType] {
			continue
		}
		seen[canonicalType] = true
		unique = append(unique, resource)
	}
	return unique
}

func GetUnusedMulti(resourceNames string, filterOpts *filters.Options, clientset kubernetes.Interface, apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, outputFormat string, opts common.Opts) (string, error) {
	resourceList := uniqueResourceKinds(strings.Split(resourceNames, ","))
	namespaces := filterOpts.Namespaces(clientset)
	resources := make(map[string]map[string][]ResourceInfo)
	var err error

	if opts.GroupBy == "namespace" {
		resources[""] = make(map[string][]ResourceInfo)
	}

	// The collectors delete on their own when the delete flag is set, but their
	// results are deleted below, so keep them from doing it a second time on the
	// names of the objects they already deleted (which carry the -DELETED suffix).
	collectOpts := opts
	collectOpts.DeleteFlag = false

	noNamespaceDiff, resourceList := retrieveNoNamespaceDiff(clientset, apiExtClient, dynamicClient, resourceList, filterOpts, collectOpts)
	if len(noNamespaceDiff) != 0 {
		for _, diff := range noNamespaceDiff {
			if len(diff.diff) != 0 {
				if opts.DeleteFlag && canDelete(filterOpts.RequestContext(), diff.kind) {
					if diff.diff, err = DeleteResource(filterOpts.RequestContext(), diff.diff, clientset, "", diff.kind, opts.NoInteractive); err != nil {
						fmt.Fprintf(os.Stderr, "Failed to delete %s %s: %v\n", diff.kind.DisplayName(), diff.diff, err)
					}
				} else if opts.DeleteFlag {
					fmt.Fprintf(os.Stderr, "Deleting %s is not supported, leaving the entries as reported\n", diff.kind.DisplayName())
				}
				switch opts.GroupBy {
				case "namespace":
					resources[""][diff.kind.ResultName()] = diff.diff
				case "resource":
					appendResources(resources, diff.kind.ResultName(), "", diff.diff)
				}
			}
		}
	}

	type namespaceResult struct {
		namespace string
		diffs     []ResourceDiff
	}

	pvSecrets := persistentVolumeSecretsOnce(filterOpts.RequestContext(), clientset)
	boundServiceAccounts := boundServiceAccountsOnce(filterOpts.RequestContext(), clientset)
	clusterRoleNames := existingClusterRoleNamesOnce(filterOpts.RequestContext(), clientset)
	namespaceJobs := make([]func() namespaceResult, 0, len(namespaces))
	for _, namespace := range namespaces {
		ns := namespace
		namespaceJobs = append(namespaceJobs, func() namespaceResult {
			return namespaceResult{
				namespace: ns,
				diffs:     retrieveNamespaceDiffs(clientset, dynamicClient, ns, resourceList, pvSecrets, boundServiceAccounts, clusterRoleNames, filterOpts, collectOpts),
			}
		})
	}

	for _, result := range utils.RunJobs(namespaceJobs, utils.MaxParallelWorkers(), resourceDiffJobPanicHandler) {
		if opts.GroupBy == "namespace" {
			resources[result.namespace] = make(map[string][]ResourceInfo)
		}

		for _, diff := range result.diffs {
			if opts.DeleteFlag {
				if diff.kind == kinds.VerticalPodAutoscaler {
					if diff.diff, err = DeleteDynamicResource(filterOpts.RequestContext(), diff.diff, dynamicClient, result.namespace, VpaGVR, opts.NoInteractive); err != nil {
						fmt.Fprintf(os.Stderr, "Failed to delete %s %s in namespace %s: %v\n", diff.kind.DisplayName(), diff.diff, result.namespace, err)
					}
				} else if canDelete(filterOpts.RequestContext(), diff.kind) {
					if diff.diff, err = DeleteResource(filterOpts.RequestContext(), diff.diff, clientset, result.namespace, diff.kind, opts.NoInteractive); err != nil {
						fmt.Fprintf(os.Stderr, "Failed to delete %s %s in namespace %s: %v\n", diff.kind.DisplayName(), diff.diff, result.namespace, err)
					}
				} else {
					fmt.Fprintf(os.Stderr, "Deleting %s is not supported, leaving the entries as reported\n", diff.kind.DisplayName())
				}
			}
			switch opts.GroupBy {
			case "namespace":
				resources[result.namespace][diff.kind.ResultName()] = diff.diff
			case "resource":
				appendResources(resources, diff.kind.ResultName(), result.namespace, diff.diff)
			}
		}
	}

	return formatResources(resources, outputFormat, opts)
}
