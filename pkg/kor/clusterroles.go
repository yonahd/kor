package kor

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"sync"

	v1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/kubernetes"
	_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

//go:embed exceptions/clusterroles/clusterroles.json
var clusterRolesConfig []byte

func retrieveUsedClusterRoles(clientset kubernetes.Interface, filterOpts *filters.Options) ([]string, error) {

	//Get a list of all namespaces
	namespaceList, err := clientset.CoreV1().Namespaces().List(filterOpts.RequestContext(), metav1.ListOptions{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to retrieve namespaces: %v\n", err)
		os.Exit(1)
	}
	roleBindingsAllNameSpaces := make([]v1.RoleBinding, 0)

	for _, ns := range namespaceList.Items {
		// Get a list of all role bindings in the specified namespace
		roleBindings, err := clientset.RbacV1().RoleBindings(ns.Name).List(filterOpts.RequestContext(), metav1.ListOptions{})
		if err != nil {
			return nil, fmt.Errorf("failed to list role bindings in namespace %s: %v", ns.Name, err)
		}

		roleBindingsAllNameSpaces = append(roleBindingsAllNameSpaces, roleBindings.Items...)
	}

	usedClusterRoles := make(map[string]bool)

	for _, rb := range roleBindingsAllNameSpaces {
		usedClusterRoles[rb.RoleRef.Name] = true
		if rb.RoleRef.Kind == "ClusterRole" {
			usedClusterRoles[rb.RoleRef.Name] = true
		}
	}

	// Get a list of all cluster role bindings in the specified namespace
	clusterRoleBindings, err := clientset.RbacV1().ClusterRoleBindings().List(filterOpts.RequestContext(), metav1.ListOptions{})

	if err != nil {
		return nil, fmt.Errorf("failed to list cluster role bindings %v", err)
	}

	for _, crb := range clusterRoleBindings.Items {
		usedClusterRoles[crb.RoleRef.Name] = true
	}

	// Get a list of all ClusterRoles
	clusterRoles, err := clientset.RbacV1().ClusterRoles().List(filterOpts.RequestContext(), metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list cluster roles %v", err)
	}
	if err := addAggregatedClusterRoles(usedClusterRoles, clusterRoles.Items); err != nil {
		return nil, err
	}

	var usedClusterRoleNames []string
	for role := range usedClusterRoles {
		usedClusterRoleNames = append(usedClusterRoleNames, role)
	}

	return usedClusterRoleNames, nil
}

// addAggregatedClusterRoles adds to used the ClusterRoles that are aggregated into a used
// ClusterRole. An aggregated ClusterRole can itself aggregate others, so it goes on until
// a pass finds nothing new.
func addAggregatedClusterRoles(used map[string]bool, clusterRoles []v1.ClusterRole) error {
	for found := true; found; {
		found = false
		for _, aggregator := range clusterRoles {
			if !used[aggregator.Name] || aggregator.AggregationRule == nil {
				continue
			}
			for _, clusterRoleSelector := range aggregator.AggregationRule.ClusterRoleSelectors {
				selector, err := metav1.LabelSelectorAsSelector(&clusterRoleSelector)
				if err != nil {
					return fmt.Errorf("invalid aggregation rule in cluster role %s: %v", aggregator.Name, err)
				}
				for _, clusterRole := range clusterRoles {
					if !used[clusterRole.Name] && selector.Matches(labels.Set(clusterRole.Labels)) {
						used[clusterRole.Name] = true
						found = true
					}
				}
			}
		}
	}
	return nil
}

// existingClusterRoles returns all ClusterRoles in the cluster. It applies no filters,
// exceptions or kor/used labels: existingClusterRoleNames uses it to check whether a
// ClusterRole exists, and retrieveClusterRoleNames filters its result to find the unused ones.
func existingClusterRoles(ctx context.Context, clientset kubernetes.Interface) ([]v1.ClusterRole, error) {
	clusterRoles, err := clientset.RbacV1().ClusterRoles().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	return clusterRoles.Items, nil
}

// existingClusterRoleNames returns the names of all ClusterRoles in the cluster, see
// existingClusterRoles.
func existingClusterRoleNames(ctx context.Context, clientset kubernetes.Interface) (sets.Set[string], error) {
	clusterRoles, err := existingClusterRoles(ctx, clientset)
	if err != nil {
		return nil, err
	}

	names := sets.New[string]()
	for _, clusterRole := range clusterRoles {
		names.Insert(clusterRole.Name)
	}
	return names, nil
}

// existingClusterRoleNamesOnce lists the ClusterRoles on the first call of the returned
// function only, so that the RoleBinding checks of all namespaces share one List.
func existingClusterRoleNamesOnce(ctx context.Context, clientset kubernetes.Interface) func() (sets.Set[string], error) {
	return sync.OnceValues(func() (sets.Set[string], error) {
		return existingClusterRoleNames(ctx, clientset)
	})
}

func retrieveClusterRoleNames(clientset kubernetes.Interface, filterOpts *filters.Options) ([]string, []ResourceInfo, error) {
	clusterRoles, err := existingClusterRoles(filterOpts.RequestContext(), clientset)
	if err != nil {
		return nil, nil, err
	}

	config, err := unmarshalConfig(clusterRolesConfig)
	if err != nil {
		return nil, nil, err
	}

	var unusedClusterRoles []ResourceInfo
	names := make([]string, 0, len(clusterRoles))

	for _, clusterRole := range clusterRoles {
		if filterOpts.IgnoreOwnerReferences && len(clusterRole.OwnerReferences) > 0 {
			continue
		}
		if pass, _ := filter.SetObject(&clusterRole).Run(filterOpts); pass {
			continue
		}

		if CheckFinalizers(clusterRole.Finalizers, clusterRole.DeletionTimestamp) {
			unusedClusterRoles = append(unusedClusterRoles, ResourceInfo{Name: clusterRole.Name, Reason: pendingDeletionReason})
			continue
		}

		if clusterRole.Labels["kor/used"] == "false" {
			unusedClusterRoles = append(unusedClusterRoles, ResourceInfo{Name: clusterRole.Name, Reason: "Marked with unused label"})
			continue
		}

		exceptionFound, err := isResourceException(clusterRole.Name, clusterRole.Namespace, config.ExceptionClusterRoles)
		if err != nil {
			return nil, nil, err
		}

		if exceptionFound {
			continue
		}

		names = append(names, clusterRole.Name)
	}
	return names, unusedClusterRoles, nil
}

func processClusterRoles(clientset kubernetes.Interface, filterOpts *filters.Options) ([]ResourceInfo, error) {
	usedClusterRoles, err := retrieveUsedClusterRoles(clientset, filterOpts)
	if err != nil {
		return nil, err
	}

	usedClusterRoles = RemoveDuplicatesAndSort(usedClusterRoles)

	clusterRoleNames, unusedClusterRoles, err := retrieveClusterRoleNames(clientset, filterOpts)
	if err != nil {
		return nil, err
	}

	var diff []ResourceInfo

	for _, name := range CalculateResourceDifference(usedClusterRoles, clusterRoleNames) {
		reason := "ClusterRole is not used by any RoleBinding or ClusterRoleBinding"
		diff = append(diff, ResourceInfo{Name: name, Reason: reason})
	}

	diff = append(diff, unusedClusterRoles...)

	return diff, nil

}

func GetUnusedClusterRoles(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	resources := make(map[string]map[string][]ResourceInfo)
	diff, err := processClusterRoles(clientset, filterOpts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to process cluster role : %v\n", err)
	}
	if opts.DeleteFlag {
		if diff, err = DeleteResource(filterOpts.RequestContext(), diff, clientset, "", "ClusterRole", opts.NoInteractive); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to delete clusterRole %s : %v\n", diff, err)
		}
	}
	switch opts.GroupBy {
	case "namespace":
		resources[""] = make(map[string][]ResourceInfo)
		resources[""]["ClusterRole"] = diff
	case "resource":
		appendResources(resources, "ClusterRole", "", diff)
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

	unusedClusterRoles, err := unusedResourceFormatter(outputFormat, outputBuffer, opts, jsonResponse)
	if err != nil {
		fmt.Printf("err: %v\n", err)
	}

	return unusedClusterRoles, nil
}
