package kor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	apiextensionsclientset "k8s.io/apiextensions-api/pkg/client/clientset/clientset"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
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
		return "node"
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
		canonicalType := getCanonicalResourceType(resource)
		switch canonicalType {
		case "customresourcedefinition":
			noNamespaceJobs = append(noNamespaceJobs, func() ResourceDiff {
				return getUnusedCrds(apiExtClient, dynamicClient, filterOpts)
			})
			markedForRemoval[counter] = true
		case "persistentvolume":
			noNamespaceJobs = append(noNamespaceJobs, func() ResourceDiff {
				return getUnusedPvs(clientset, filterOpts)
			})
			markedForRemoval[counter] = true
		case "clusterrole":
			noNamespaceJobs = append(noNamespaceJobs, func() ResourceDiff {
				return getUnusedClusterRoles(clientset, filterOpts)
			})
			markedForRemoval[counter] = true
		case "clusterrolebinding":
			noNamespaceJobs = append(noNamespaceJobs, func() ResourceDiff {
				return getUnusedClusterRoleBindings(clientset, filterOpts, opts)
			})
			markedForRemoval[counter] = true
		case "storageclass":
			noNamespaceJobs = append(noNamespaceJobs, func() ResourceDiff {
				return getUnusedStorageClasses(clientset, filterOpts)
			})
			markedForRemoval[counter] = true
		case "volumeattachment":
			noNamespaceJobs = append(noNamespaceJobs, func() ResourceDiff {
				return getUnusedVolumeAttachments(clientset, filterOpts)
			})
			markedForRemoval[counter] = true
		case "priorityclass":
			noNamespaceJobs = append(noNamespaceJobs, func() ResourceDiff {
				return getUnusedPriorityClasses(clientset, filterOpts)
			})
			markedForRemoval[counter] = true
		case "node":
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

func retrieveNamespaceDiffs(clientset kubernetes.Interface, namespace string, resourceList []string, pvSecrets func() (map[string][]string, error), clusterRoleNames func() (sets.Set[string], error), filterOpts *filters.Options, opts common.Opts) []ResourceDiff {
	return retrieveResourceDiffs(resourceList, func(resource string) ResourceDiff {
		canonicalType := getCanonicalResourceType(resource)
		switch canonicalType {
		case "configmap":
			return getUnusedCMs(clientset, namespace, filterOpts, opts)
		case "service":
			return getUnusedSVCs(clientset, namespace, filterOpts, opts)
		case "secret":
			return getUnusedSecrets(clientset, namespace, pvSecrets, filterOpts, opts)
		case "serviceaccount":
			return getUnusedServiceAccounts(clientset, namespace, filterOpts, opts)
		case "deployment":
			return getUnusedDeployments(clientset, namespace, filterOpts, opts)
		case "statefulset":
			return getUnusedStatefulSets(clientset, namespace, filterOpts, opts)
		case "role":
			return getUnusedRoles(clientset, namespace, filterOpts, opts)
		case "horizontalpodautoscaler":
			return getUnusedHpas(clientset, namespace, filterOpts, opts)
		case "persistentvolumeclaim":
			return getUnusedPvcs(clientset, namespace, filterOpts, opts)
		case "ingress":
			return getUnusedIngresses(clientset, namespace, filterOpts, opts)
		case "poddisruptionbudget":
			return getUnusedPdbs(clientset, namespace, filterOpts, opts)
		case "pod":
			return getUnusedPods(clientset, namespace, filterOpts, opts)
		case "job":
			return getUnusedJobs(clientset, namespace, filterOpts, opts)
		case "replicaset":
			return getUnusedReplicaSets(clientset, namespace, filterOpts, opts)
		case "daemonset":
			return getUnusedDaemonSets(clientset, namespace, filterOpts, opts)
		case "networkpolicy":
			return getUnusedNetworkPolicies(clientset, namespace, filterOpts, opts)
		case "rolebinding":
			return getUnusedRoleBindings(clientset, namespace, clusterRoleNames, filterOpts, opts)
		default:
			fmt.Printf("resource type %q is not supported\n", resource)
			return ResourceDiff{}
		}
	})
}

// deleteResourceType maps the type name used in the results (for example "Pvc")
// to the key DeleteResource knows (for example "PVC"). It reports false for
// types that cannot be deleted, such as "Crd".
func deleteResourceType(ctx context.Context, resourceType string) (string, bool) {
	for deletable := range DeleteResourceCmd(ctx) {
		if strings.EqualFold(deletable, resourceType) {
			return deletable, true
		}
	}
	return resourceType, false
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
				if deleteType, deletable := deleteResourceType(filterOpts.RequestContext(), diff.resourceType); opts.DeleteFlag && deletable {
					if diff.diff, err = DeleteResource(filterOpts.RequestContext(), diff.diff, clientset, "", deleteType, opts.NoInteractive); err != nil {
						fmt.Fprintf(os.Stderr, "Failed to delete %s %s: %v\n", diff.resourceType, diff.diff, err)
					}
				} else if opts.DeleteFlag {
					fmt.Fprintf(os.Stderr, "Deleting %s is not supported, leaving the entries as reported\n", diff.resourceType)
				}
				switch opts.GroupBy {
				case "namespace":
					resources[""][diff.resourceType] = diff.diff
				case "resource":
					appendResources(resources, diff.resourceType, "", diff.diff)
				}
			}
		}
	}

	type namespaceResult struct {
		namespace string
		diffs     []ResourceDiff
	}

	pvSecrets := persistentVolumeSecretsOnce(filterOpts.RequestContext(), clientset)
	clusterRoleNames := existingClusterRoleNamesOnce(filterOpts.RequestContext(), clientset)
	namespaceJobs := make([]func() namespaceResult, 0, len(namespaces))
	for _, namespace := range namespaces {
		ns := namespace
		namespaceJobs = append(namespaceJobs, func() namespaceResult {
			return namespaceResult{
				namespace: ns,
				diffs:     retrieveNamespaceDiffs(clientset, ns, resourceList, pvSecrets, clusterRoleNames, filterOpts, collectOpts),
			}
		})
	}

	for _, result := range utils.RunJobs(namespaceJobs, utils.MaxParallelWorkers(), resourceDiffJobPanicHandler) {
		if opts.GroupBy == "namespace" {
			resources[result.namespace] = make(map[string][]ResourceInfo)
		}

		for _, diff := range result.diffs {
			if deleteType, deletable := deleteResourceType(filterOpts.RequestContext(), diff.resourceType); opts.DeleteFlag && deletable {
				if diff.diff, err = DeleteResource(filterOpts.RequestContext(), diff.diff, clientset, result.namespace, deleteType, opts.NoInteractive); err != nil {
					fmt.Fprintf(os.Stderr, "Failed to delete %s %s in namespace %s: %v\n", diff.resourceType, diff.diff, result.namespace, err)
				}
			}
			switch opts.GroupBy {
			case "namespace":
				resources[result.namespace][diff.resourceType] = diff.diff
			case "resource":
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

	unusedMulti, err := unusedResourceFormatter(outputFormat, outputBuffer, opts, jsonResponse)
	if err != nil {
		fmt.Printf("err: %v\n", err)
	}

	return unusedMulti, nil
}
