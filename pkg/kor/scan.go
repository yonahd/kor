package kor

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

const unusedLabelReason = "Marked with unused label"

// object is implemented by the pointers to all Kubernetes API types.
type object interface {
	metav1.Object
	runtime.Object
}

// objectPointer lets the generic functions take the Items of a list, which are
// values, and hand out the pointers that implement object.
type objectPointer[T any] interface {
	*T
	object
}

// commonChecks are the checks every resource goes through before its usage matters.
type commonChecks struct {
	filterOpts *filters.Options
	exceptions []ExceptionResource
	// exceptionsFirst also skips the exceptions that are pending deletion or
	// marked with kor/used=false. By default those are reported.
	exceptionsFirst bool
	// reportMarkedOwned reports resources that are pending deletion or marked
	// with kor/used=false even if --ignore-owner-references would skip them.
	reportMarkedOwned bool
	// ignoreFinalizers treats resources that are pending deletion like any other.
	ignoreFinalizers bool
}

// apply reports in done whether the common checks settle obj. If they do, reason
// says why it is unused, or is empty if obj has to be skipped.
func (c commonChecks) apply(obj object) (reason string, done bool, err error) {
	if pass, _ := filter.SetObject(obj).Run(c.filterOpts); pass {
		return "", true, nil
	}

	skipOwned := c.filterOpts.IgnoreOwnerReferences && len(obj.GetOwnerReferences()) > 0
	if skipOwned && !c.reportMarkedOwned {
		return "", true, nil
	}

	exceptionFound, err := isResourceException(obj.GetName(), obj.GetNamespace(), c.exceptions)
	if err != nil {
		return "", false, err
	}

	if exceptionFound && c.exceptionsFirst {
		return "", true, nil
	}

	if !c.ignoreFinalizers && CheckFinalizers(obj.GetFinalizers(), obj.GetDeletionTimestamp()) {
		return pendingDeletionReason, true, nil
	}

	if obj.GetLabels()["kor/used"] == "false" {
		return unusedLabelReason, true, nil
	}

	return "", skipOwned || exceptionFound, nil
}

// findUnused returns the unused resources among items, in order. The ones the
// common checks leave open are passed to isUnused, which returns whether the
// resource is unused and the reason to report if it is.
func findUnused[T any, P objectPointer[T]](items []T, checks commonChecks, isUnused func(P) (reason string, unused bool, err error)) ([]ResourceInfo, error) {
	var unusedResources []ResourceInfo

	for i := range items {
		obj := P(&items[i])

		reason, done, err := checks.apply(obj)
		if err != nil {
			return nil, err
		}

		unused := reason != ""
		if !done {
			if reason, unused, err = isUnused(obj); err != nil {
				return nil, err
			}
		}

		if unused {
			unusedResources = append(unusedResources, ResourceInfo{Name: obj.GetName(), Reason: reason})
		}
	}

	return unusedResources, nil
}

// splitCandidates is for resources whose usage is found by looking for references
// to their name. It returns the names the common checks leave open, to compare
// with the references, and the resources that are unused regardless of them.
func splitCandidates[T any, P objectPointer[T]](items []T, checks commonChecks) (candidates []string, unused []ResourceInfo, err error) {
	candidates = make([]string, 0, len(items))

	unused, err = findUnused(items, checks, func(obj P) (string, bool, error) {
		candidates = append(candidates, obj.GetName())
		return "", false, nil
	})
	if err != nil {
		return nil, nil, err
	}

	return candidates, unused, nil
}

// unreferenced returns the candidates that are not among the used names.
func unreferenced(used, candidates []string, reason string) []ResourceInfo {
	var unused []ResourceInfo
	for _, name := range CalculateResourceDifference(used, candidates) {
		unused = append(unused, ResourceInfo{Name: name, Reason: reason})
	}
	return unused
}

// deleteUnused deletes the unused resources if --delete is set, and returns them
// with the outcome. Without the flag it returns them as they are.
func deleteUnused(resourceType string, unused []ResourceInfo, clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) []ResourceInfo {
	if !opts.DeleteFlag {
		return unused
	}

	ctx := filterOpts.RequestContext()
	deleteType, _ := deleteResourceType(ctx, resourceType)
	deleted, err := DeleteResource(ctx, unused, clientset, namespace, deleteType, opts.NoInteractive)
	if err != nil {
		location := ""
		if namespace != "" {
			location = " in namespace " + namespace
		}
		fmt.Fprintf(os.Stderr, "Failed to delete %s %s%s: %v\n", deleteType, deleted, location, err)
	}
	return deleted
}

// namespacedScan finds the unused resources of one type in a namespace, and
// deletes them if --delete is set.
type namespacedScan func(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]ResourceInfo, error)

// clusterScan finds the unused resources of one cluster-scoped type.
type clusterScan func(clientset kubernetes.Interface, filterOpts *filters.Options) ([]ResourceInfo, error)

// getUnusedNamespaced runs scan in all selected namespaces and formats the result.
func getUnusedNamespaced(resourceType string, scan namespacedScan, filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return formatResources(scanNamespaces(resourceType, scan, filterOpts, clientset, opts), outputFormat, opts)
}

// getUnusedNamespacedOmitEmpty is getUnusedNamespaced without the namespaces that
// have no unused resources, which --verbose and --show-reason otherwise show.
func getUnusedNamespacedOmitEmpty(resourceType string, scan namespacedScan, filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	resources := scanNamespaces(resourceType, scan, filterOpts, clientset, opts)
	maps.DeleteFunc(resources, func(_ string, group map[string][]ResourceInfo) bool {
		for _, unused := range group {
			if unused != nil {
				return false
			}
		}
		return true
	})
	return formatResources(resources, outputFormat, opts)
}

func scanNamespaces(resourceType string, scan namespacedScan, filterOpts *filters.Options, clientset kubernetes.Interface, opts common.Opts) map[string]map[string][]ResourceInfo {
	resources := make(map[string]map[string][]ResourceInfo)
	for _, namespace := range filterOpts.Namespaces(clientset) {
		unused, err := scan(clientset, namespace, filterOpts, opts)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to process namespace %s: %v\n", namespace, err)
			continue
		}
		groupResources(resources, resourceType, namespace, unused, opts)
	}
	return resources
}

// getUnusedClusterScoped runs scan, deletes what it finds if --delete is set, and
// formats the result.
func getUnusedClusterScoped(resourceType string, scan clusterScan, filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	unused, err := scan(clientset, filterOpts)
	unused = deleteUnused(resourceType, unused, clientset, "", filterOpts, opts)
	return formatClusterScoped(resourceType, unused, err, outputFormat, opts)
}

// formatClusterScoped formats the result of scanning a cluster-scoped type. Like
// for a namespace that fails, a scan error is only printed.
func formatClusterScoped(resourceType string, unused []ResourceInfo, scanErr error, outputFormat string, opts common.Opts) (string, error) {
	if scanErr != nil {
		fmt.Fprintf(os.Stderr, "Failed to process %s: %v\n", resourceType, scanErr)
	}
	resources := make(map[string]map[string][]ResourceInfo)
	groupResources(resources, resourceType, "", unused, opts)
	return formatResources(resources, outputFormat, opts)
}

// groupResources adds the unused resources of one type and namespace to resources
// in the layout --group-by asks for.
func groupResources(resources map[string]map[string][]ResourceInfo, resourceType, namespace string, unused []ResourceInfo, opts common.Opts) {
	switch opts.GroupBy {
	case "namespace":
		resources[namespace] = map[string][]ResourceInfo{resourceType: unused}
	case "resource":
		appendResources(resources, resourceType, namespace, unused)
	}
}

// formatResources is renderResources for the commands that print an error next to
// their result instead of returning it.
func formatResources(resources map[string]map[string][]ResourceInfo, outputFormat string, opts common.Opts) (string, error) {
	output, err := renderResources(resources, outputFormat, opts)
	if err != nil {
		fmt.Printf("err: %v\n", err)
	}
	return output, nil
}

// renderResources renders grouped resources in the output format and sends them to
// Slack if that is configured.
func renderResources(resources map[string]map[string][]ResourceInfo, outputFormat string, opts common.Opts) (string, error) {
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

	return unusedResourceFormatter(outputFormat, outputBuffer, opts, jsonResponse)
}
