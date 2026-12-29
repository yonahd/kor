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

//go:embed exceptions/rolebindings/rolebindings.json
var roleBindingsConfig []byte

// Filter out subjects base on Kind, can be later used for User and Group
func filterSubjects(subjects []v1.Subject, kind string) []v1.Subject {
	var serviceAccountSubjects []v1.Subject
	for _, subject := range subjects {
		if subject.Kind == kind {
			serviceAccountSubjects = append(serviceAccountSubjects, subject)
		}
	}
	return serviceAccountSubjects
}

// Check if any valid service accounts exist in the RoleBinding.
// serviceAccountNames holds the service accounts of the RoleBinding namespace. A subject
// without a namespace refers to that namespace, any other subject is looked up in its own namespace.
func isUsingValidServiceAccount(ctx context.Context, clientset kubernetes.Interface, namespace string, serviceAccounts []v1.Subject, serviceAccountNames sets.Set[string]) bool {
	for _, sa := range serviceAccounts {
		if sa.Namespace == "" || sa.Namespace == namespace {
			if serviceAccountNames.Has(sa.Name) {
				return true
			}
			continue
		}

		_, err := clientset.CoreV1().ServiceAccounts(sa.Namespace).Get(ctx, sa.Name, metav1.GetOptions{})
		if err == nil {
			return true
		}
		// Only NotFound proves the service account is missing, so do not report the RoleBinding on other errors.
		if !core.IsMissing(err) {
			fmt.Fprintf(os.Stderr, "Warning: failed to get ServiceAccount %s/%s, assuming it exists: %v\n", sa.Namespace, sa.Name, err)
			return true
		}
	}
	return false
}

func validateRoleReference(rb v1.RoleBinding, roleNames, clusterRoleNames sets.Set[string]) *core.ResourceInfo {
	if rb.RoleRef.Kind == "Role" && !roleNames.Has(rb.RoleRef.Name) {
		return &core.ResourceInfo{Name: rb.Name, Reason: "RoleBinding references a non-existing Role"}
	}

	if rb.RoleRef.Kind == "ClusterRole" && !clusterRoleNames.Has(rb.RoleRef.Name) {
		return &core.ResourceInfo{Name: rb.Name, Reason: "RoleBinding references a non-existing ClusterRole"}
	}

	return nil
}

// processNamespaceRoleBindings reports the unused RoleBindings of namespace. clusterRoleNames are
// the names of all ClusterRoles in the cluster, see existingClusterRoleNames.
func processNamespaceRoleBindings(clientset kubernetes.Interface, namespace string, clusterRoleNames sets.Set[string], filterOpts *filters.Options, opts common.Opts) ([]core.ResourceInfo, error) {
	roleBindingsList, err := clientset.RbacV1().RoleBindings(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	roleNames, err := existingRoleNames(filterOpts.RequestContext(), clientset, namespace)
	if err != nil {
		return nil, err
	}

	serviceAccountNames, err := existingServiceAccountNames(filterOpts.RequestContext(), clientset, namespace)
	if err != nil {
		return nil, err
	}

	config, err := core.UnmarshalConfig(roleBindingsConfig)
	if err != nil {
		return nil, err
	}

	unused, err := core.FindUnused(roleBindingsList.Items, core.CommonChecks{FilterOpts: filterOpts, Exceptions: config.ExceptionRoleBindings}, func(rb *v1.RoleBinding) (string, bool, error) {
		if roleReferenceIssue := validateRoleReference(*rb, roleNames, clusterRoleNames); roleReferenceIssue != nil {
			return roleReferenceIssue.Reason, true, nil
		}

		if len(rb.Subjects) == 0 {
			return "RoleBinding has no subjects", true, nil
		}

		serviceAccountSubjects := filterSubjects(rb.Subjects, "ServiceAccount")

		// If other kinds (Users/Groups) are used, we assume they exists for now
		if len(serviceAccountSubjects) != len(rb.Subjects) {
			return "", false, nil
		}

		// Check if RoleBinding uses a valid service account
		valid := isUsingValidServiceAccount(filterOpts.RequestContext(), clientset, namespace, serviceAccountSubjects, serviceAccountNames)
		return "RoleBinding references a non-existing ServiceAccount", !valid, nil
	})
	if err != nil {
		return nil, err
	}

	return core.DeleteUnused("RoleBinding", unused, clientset, namespace, filterOpts, opts), nil
}

func GetUnusedRoleBindings(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	clusterRoleNames, err := existingClusterRoleNames(filterOpts.RequestContext(), clientset)
	if err != nil {
		return "", err
	}

	scan := func(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]core.ResourceInfo, error) {
		return processNamespaceRoleBindings(clientset, namespace, clusterRoleNames, filterOpts, opts)
	}
	return core.GetUnusedNamespaced("RoleBinding", scan, filterOpts, clientset, outputFormat, opts)
}
