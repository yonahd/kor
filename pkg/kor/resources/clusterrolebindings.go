package resources

import (
	"context"
	_ "embed"
	"fmt"
	"os"

	v1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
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
		if !core.IsMissing(err) {
			fmt.Fprintf(os.Stderr, "Warning: failed to get ServiceAccount %s/%s, assuming it exists: %v\n", subject.Namespace, subject.Name, err)
			return true
		}
	}
	return false // No ServiceAccounts exist
}

func validateClusterRoleReference(crb v1.ClusterRoleBinding, clusterRoleNames sets.Set[string]) *core.ResourceInfo {
	if crb.RoleRef.Kind == "ClusterRole" && !clusterRoleNames.Has(crb.RoleRef.Name) {
		return &core.ResourceInfo{Name: crb.Name, Reason: "ClusterRoleBinding references a non-existing ClusterRole"}
	}

	return nil
}

func processClusterRoleBindings(clientset kubernetes.Interface, filterOpts *filters.Options, opts common.Opts) ([]core.ResourceInfo, error) {
	clusterRoleBindingsList, err := clientset.RbacV1().ClusterRoleBindings().List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	clusterRoleNames, err := existingClusterRoleNames(filterOpts.RequestContext(), clientset)
	if err != nil {
		return nil, err
	}

	config, err := core.UnmarshalConfig(clusterRoleBindingsConfig)
	if err != nil {
		return nil, err
	}

	unused, err := core.FindUnused(clusterRoleBindingsList.Items, core.CommonChecks{FilterOpts: filterOpts, Exceptions: config.ExceptionClusterRoleBindings}, func(crb *v1.ClusterRoleBinding) (string, bool, error) {
		if clusterRoleReferenceIssue := validateClusterRoleReference(*crb, clusterRoleNames); clusterRoleReferenceIssue != nil {
			return clusterRoleReferenceIssue.Reason, true, nil
		}

		if len(crb.Subjects) == 0 {
			return "ClusterRoleBinding has no subjects", true, nil
		}

		// Check if ClusterRoleBinding uses valid subjects (ServiceAccounts and/or Users/Groups)
		valid := isUsingValidServiceAccountClusterScoped(filterOpts.RequestContext(), crb.Subjects, clientset)
		return "ClusterRoleBinding references a non-existing ServiceAccount", !valid, nil
	})
	if err != nil {
		return nil, err
	}

	return core.DeleteUnused("ClusterRoleBinding", unused, clientset, "", filterOpts, opts), nil
}

func GetUnusedClusterRoleBindings(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	unused, err := processClusterRoleBindings(clientset, filterOpts, opts)
	return core.FormatClusterScoped("ClusterRoleBinding", unused, err, outputFormat, opts)
}
