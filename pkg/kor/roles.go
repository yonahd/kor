package kor

import (
	"context"
	_ "embed"
	"fmt"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/kubernetes"
	_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kinds"
)

//go:embed exceptions/roles/roles.json
var rolesConfig []byte

func retrieveUsedRoles(ctx context.Context, clientset kubernetes.Interface, namespace string) ([]string, error) {
	// Get a list of all RoleBindings in the specified namespace
	roleBindings, err := clientset.RbacV1().RoleBindings(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list RoleBindings in namespace %s: %v", namespace, err)
	}

	usedRoles := make(map[string]bool)
	for _, rb := range roleBindings.Items {
		// A RoleBinding can also reference a ClusterRole, which may have the name of a Role
		if rb.RoleRef.Kind == string(kinds.Role) {
			usedRoles[rb.RoleRef.Name] = true
		}
	}

	var usedRoleNames []string
	for role := range usedRoles {
		usedRoleNames = append(usedRoleNames, role)
	}

	return usedRoleNames, nil
}

// existingRoleNames returns the names of all Roles in the namespace. It applies no filters,
// exceptions or kor/used labels: use it to check whether a Role exists, and
// retrieveRoleNames to find the unused ones.
func existingRoleNames(ctx context.Context, clientset kubernetes.Interface, namespace string) (sets.Set[string], error) {
	roles, err := clientset.RbacV1().Roles(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	names := sets.New[string]()
	for _, role := range roles.Items {
		names.Insert(role.Name)
	}
	return names, nil
}

func retrieveRoleNames(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options) ([]string, []ResourceInfo, error) {
	roles, err := clientset.RbacV1().Roles(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, nil, err
	}

	config, err := unmarshalConfig(rolesConfig)
	if err != nil {
		return nil, nil, err
	}

	return splitCandidates(roles.Items, commonChecks{filterOpts: filterOpts, exceptions: config.ExceptionRoles})
}

func processNamespaceRoles(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]ResourceInfo, error) {
	usedRoles, err := retrieveUsedRoles(filterOpts.RequestContext(), clientset, namespace)
	if err != nil {
		return nil, err
	}

	usedRoles = RemoveDuplicatesAndSort(usedRoles)

	roleInfos, unusedRoleNames, err := retrieveRoleNames(clientset, namespace, filterOpts)
	if err != nil {
		return nil, err
	}

	diff := unreferenced(usedRoles, roleInfos, "Role is not in use")
	diff = append(diff, unusedRoleNames...)

	return deleteUnused(kinds.Role, diff, clientset, namespace, filterOpts, opts), nil
}

func GetUnusedRoles(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return getUnusedNamespaced(kinds.Role, processNamespaceRoles, filterOpts, clientset, outputFormat, opts)
}
