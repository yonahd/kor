package kor

import (
	"fmt"
	"os"
	"strings"

	apiextensionsclientset "k8s.io/apiextensions-api/pkg/client/clientset/clientset"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kor/resources"
	"github.com/yonahd/kor/pkg/utils"
)

func retrieveResourceDiffs(resourceList []string, diffRetriever func(resource string) core.ResourceDiff) []core.ResourceDiff {
	resourceJobs := make([]func() core.ResourceDiff, 0, len(resourceList))
	for _, resource := range resourceList {
		resourceName := resource
		resourceJobs = append(resourceJobs, func() core.ResourceDiff {
			return diffRetriever(resourceName)
		})
	}

	return utils.RunJobs(resourceJobs, utils.MaxParallelWorkers(), core.ResourceDiffJobPanicHandler)
}

func getCanonicalResourceType(resourceName string) string {
	resourceName = strings.ToLower(resourceName)

	// metrics.k8s.io also serves "nodes", without a singular name.
	if resourceName == "nodes" {
		return "node"
	}

	if _, exists := core.ResourceKindList[resourceName]; exists {
		return resourceName
	}

	for singular, resourceKind := range core.ResourceKindList {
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

func retrieveNoNamespaceDiff(clientset kubernetes.Interface, apiExtClient apiextensionsclientset.Interface, dynamicClient dynamic.Interface, resourceList []string, filterOpts *filters.Options, opts common.Opts) ([]core.ResourceDiff, []string) {
	collectors := make(map[string]func() core.ResourceDiff)
	for _, collector := range resources.ClusterCollectors(clientset, apiExtClient, dynamicClient, filterOpts, opts) {
		collectors[collector.Kind] = collector.Collect
	}

	var noNamespaceJobs []func() core.ResourceDiff
	var namespacedResourceList []string
	for _, resource := range resourceList {
		if collect, ok := collectors[getCanonicalResourceType(resource)]; ok {
			noNamespaceJobs = append(noNamespaceJobs, collect)
		} else {
			namespacedResourceList = append(namespacedResourceList, resource)
		}
	}

	noNamespaceDiff := utils.RunJobs(noNamespaceJobs, utils.MaxParallelWorkers(), core.ResourceDiffJobPanicHandler)
	return noNamespaceDiff, namespacedResourceList
}

func retrieveNamespaceDiffs(collectors []core.NamespacedCollector, namespace string, resourceList []string) []core.ResourceDiff {
	return retrieveResourceDiffs(resourceList, func(resource string) core.ResourceDiff {
		canonicalType := getCanonicalResourceType(resource)
		for _, collector := range collectors {
			if collector.Kind == canonicalType {
				return collector.Collect(namespace)
			}
		}
		fmt.Printf("resource type %q is not supported\n", resource)
		return core.ResourceDiff{}
	})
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
	resources := make(map[string]map[string][]core.ResourceInfo)
	var err error

	if opts.GroupBy == "namespace" {
		resources[""] = make(map[string][]core.ResourceInfo)
	}

	// The collectors delete on their own when the delete flag is set, but their
	// results are deleted below, so keep them from doing it a second time on the
	// names of the objects they already deleted (which carry the -DELETED suffix).
	collectOpts := opts
	collectOpts.DeleteFlag = false

	noNamespaceDiff, resourceList := retrieveNoNamespaceDiff(clientset, apiExtClient, dynamicClient, resourceList, filterOpts, collectOpts)
	if len(noNamespaceDiff) != 0 {
		for _, diff := range noNamespaceDiff {
			if len(diff.Diff) != 0 {
				if opts.DeleteFlag {
					var deletable bool
					if diff.Diff, deletable, err = deleteDiff(filterOpts.RequestContext(), clientset, dynamicClient, diff, "", opts.NoInteractive); err != nil {
						fmt.Fprintf(os.Stderr, "Failed to delete %s %s: %v\n", diff.ResourceType, diff.Diff, err)
					} else if !deletable {
						fmt.Fprintf(os.Stderr, "Deleting %s is not supported, leaving the entries as reported\n", diff.ResourceType)
					}
				}
				switch opts.GroupBy {
				case "namespace":
					resources[""][diff.ResourceType] = diff.Diff
				case "resource":
					core.AppendResources(resources, diff.ResourceType, "", diff.Diff)
				}
			}
		}
	}

	type namespaceResult struct {
		namespace string
		diffs     []core.ResourceDiff
	}

	collectors := namespacedCollectors(clientset, dynamicClient, filterOpts, collectOpts, true)
	namespaceJobs := make([]func() namespaceResult, 0, len(namespaces))
	for _, namespace := range namespaces {
		ns := namespace
		namespaceJobs = append(namespaceJobs, func() namespaceResult {
			return namespaceResult{
				namespace: ns,
				diffs:     retrieveNamespaceDiffs(collectors, ns, resourceList),
			}
		})
	}

	for _, result := range utils.RunJobs(namespaceJobs, utils.MaxParallelWorkers(), core.ResourceDiffJobPanicHandler) {
		if opts.GroupBy == "namespace" {
			resources[result.namespace] = make(map[string][]core.ResourceInfo)
		}

		for _, diff := range result.diffs {
			if opts.DeleteFlag {
				if diff.Diff, _, err = deleteDiff(filterOpts.RequestContext(), clientset, dynamicClient, diff, result.namespace, opts.NoInteractive); err != nil {
					fmt.Fprintf(os.Stderr, "Failed to delete %s %s in namespace %s: %v\n", diff.ResourceType, diff.Diff, result.namespace, err)
				}
			}
			switch opts.GroupBy {
			case "namespace":
				resources[result.namespace][diff.ResourceType] = diff.Diff
			case "resource":
				core.AppendResources(resources, diff.ResourceType, result.namespace, diff.Diff)
			}
		}
	}

	return core.FormatResources(resources, outputFormat, opts)
}
