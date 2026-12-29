package kor

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"

	v1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

//go:embed exceptions/clusterrolebindings/clusterrolebindings.json
var clusterRoleBindingsConfig []byte

// Check if any valid service accounts exist in the ClusterRoleBinding by querying directly
func isUsingValidServiceAccountClusterScoped(ctx context.Context, subjects []v1.Subject, clientset kubernetes.Interface) bool {
	for _, subject := range subjects {
		// If we encounter non-ServiceAccount subjects (Users/Groups), assume they exist
		if subject.Kind != "ServiceAccount" {
			return true
		}
		// Query directly for the service account in its namespace
		_, err := clientset.CoreV1().ServiceAccounts(subject.Namespace).Get(ctx, subject.Name, metav1.GetOptions{})
		if err == nil {
			return true // At least one ServiceAccount exists
		}
		// Only NotFound proves the service account is missing, so do not report the ClusterRoleBinding on other errors.
		if !isMissing(err) {
			fmt.Fprintf(os.Stderr, "Warning: failed to get ServiceAccount %s/%s, assuming it exists: %v\n", subject.Namespace, subject.Name, err)
			return true
		}
	}
	return false // No ServiceAccounts exist
}

func validateClusterRoleReference(crb v1.ClusterRoleBinding, clusterRoleNames sets.Set[string]) *ResourceInfo {
	if crb.RoleRef.Kind == "ClusterRole" && !clusterRoleNames.Has(crb.RoleRef.Name) {
		return &ResourceInfo{Name: crb.Name, Reason: "ClusterRoleBinding references a non-existing ClusterRole"}
	}

	return nil
}

func processClusterRoleBindings(clientset kubernetes.Interface, filterOpts *filters.Options, opts common.Opts) ([]ResourceInfo, error) {
	clusterRoleBindingsList, err := clientset.RbacV1().ClusterRoleBindings().List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	clusterRoleNames, err := existingClusterRoleNames(filterOpts.RequestContext(), clientset)
	if err != nil {
		return nil, err
	}

	config, err := unmarshalConfig(clusterRoleBindingsConfig)
	if err != nil {
		return nil, err
	}

	var unusedClusterRoleBindingNames []ResourceInfo

	for _, crb := range clusterRoleBindingsList.Items {
		// Skip resources with ownerReferences if the general flag is set
		if filterOpts.IgnoreOwnerReferences && len(crb.OwnerReferences) > 0 {
			continue
		}

		if pass, _ := filter.SetObject(&crb).Run(filterOpts); pass {
			continue
		}

		if CheckFinalizers(crb.Finalizers, crb.DeletionTimestamp) {
			unusedClusterRoleBindingNames = append(unusedClusterRoleBindingNames, ResourceInfo{Name: crb.Name, Reason: pendingDeletionReason})
			continue
		}

		if crb.Labels["kor/used"] == "false" {
			reason := "Marked with unused label"
			unusedClusterRoleBindingNames = append(unusedClusterRoleBindingNames, ResourceInfo{Name: crb.Name, Reason: reason})
			continue
		}

		if exceptionFound, err := isResourceException(crb.Name, "", config.ExceptionClusterRoleBindings); err != nil {
			return nil, err
		} else if exceptionFound {
			continue
		}

		clusterRoleReferenceIssue := validateClusterRoleReference(crb, clusterRoleNames)
		if clusterRoleReferenceIssue != nil {
			unusedClusterRoleBindingNames = append(unusedClusterRoleBindingNames, *clusterRoleReferenceIssue)
			continue
		}

		if len(crb.Subjects) == 0 {
			unusedClusterRoleBindingNames = append(unusedClusterRoleBindingNames, ResourceInfo{Name: crb.Name, Reason: "ClusterRoleBinding has no subjects"})
			continue
		}

		// Check if ClusterRoleBinding uses valid subjects (ServiceAccounts and/or Users/Groups)
		if !isUsingValidServiceAccountClusterScoped(filterOpts.RequestContext(), crb.Subjects, clientset) {
			unusedClusterRoleBindingNames = append(unusedClusterRoleBindingNames, ResourceInfo{Name: crb.Name, Reason: "ClusterRoleBinding references a non-existing ServiceAccount"})
		}
	}
	if opts.DeleteFlag {
		if unusedClusterRoleBindingNames, err = DeleteResource(filterOpts.RequestContext(), unusedClusterRoleBindingNames, clientset, "", "ClusterRoleBinding", opts.NoInteractive); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to delete ClusterRoleBinding %s: %v\n", unusedClusterRoleBindingNames, err)
		}
	}
	return unusedClusterRoleBindingNames, nil
}

func GetUnusedClusterRoleBindings(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	resources := make(map[string]map[string][]ResourceInfo)
	diff, err := processClusterRoleBindings(clientset, filterOpts, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to process clusterrolebindings: %v\n", err)
	}
	switch opts.GroupBy {
	case "namespace":
		resources[""] = make(map[string][]ResourceInfo)
		resources[""]["ClusterRoleBinding"] = diff
	case "resource":
		appendResources(resources, "ClusterRoleBinding", "", diff)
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

	unusedClusterRoleBindings, err := unusedResourceFormatter(outputFormat, outputBuffer, opts, jsonResponse)
	if err != nil {
		fmt.Printf("err: %v\n", err)
	}

	return unusedClusterRoleBindings, nil
}
