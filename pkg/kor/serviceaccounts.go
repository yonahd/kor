package kor

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

//go:embed exceptions/serviceaccounts/serviceaccounts.json
var serviceAccountsConfig []byte

func getServiceAccountsFromClusterRoleBindings(ctx context.Context, clientset kubernetes.Interface, namespace string) ([]string, error) {
	// Get a list of all role bindings in the specified namespace
	roleBindings, err := clientset.RbacV1().ClusterRoleBindings().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list role bindings in namespace %s: %v", namespace, err)
	}

	// Create a slice to store service account names
	var serviceAccounts []string

	// Extract service account names from the role bindings
	for _, rb := range roleBindings.Items {
		if pass := filters.KorLabelFilter(&rb, &filters.Options{}); pass {
			continue
		}

		for _, subject := range rb.Subjects {

			if subject.Kind == "ServiceAccount" {
				serviceAccounts = append(serviceAccounts, subject.Name)
			}
		}
	}

	return serviceAccounts, nil
}

func getServiceAccountsFromRoleBindings(ctx context.Context, clientset kubernetes.Interface, namespace string) ([]string, error) {
	// Get a list of all role bindings in the specified namespace
	roleBindings, err := clientset.RbacV1().RoleBindings(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list role bindings in namespace %s: %v", namespace, err)
	}

	// Create a slice to store service account names
	var serviceAccounts []string

	// Extract service account names from the role bindings
	for _, rb := range roleBindings.Items {
		if rb.Labels["kor/used"] == "true" {
			continue
		}

		for _, subject := range rb.Subjects {
			if subject.Kind == "ServiceAccount" {
				serviceAccounts = append(serviceAccounts, subject.Name)
			}
		}
	}

	return serviceAccounts, nil
}

func retrieveUsedSA(ctx context.Context, clientset kubernetes.Interface, namespace string) ([]string, []string, []string, error) {

	var podServiceAccounts []string

	pods, err := clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, nil, nil, err
	}

	// Extract service account names from pods
	for _, pod := range pods.Items {
		if pod.Spec.ServiceAccountName != "" {
			podServiceAccounts = append(podServiceAccounts, pod.Spec.ServiceAccountName)
		}
	}

	roleServiceAccounts, err := getServiceAccountsFromRoleBindings(ctx, clientset, namespace)
	if err != nil {
		return nil, nil, nil, err
	}
	clusterRoleServiceAccounts, err := getServiceAccountsFromClusterRoleBindings(ctx, clientset, namespace)
	if err != nil {
		return nil, nil, nil, err
	}
	return podServiceAccounts, roleServiceAccounts, clusterRoleServiceAccounts, nil
}

// existingServiceAccountNames returns the names of all ServiceAccounts in the namespace. It
// applies no filters or kor/used labels: use it to check whether a ServiceAccount exists, and
// retrieveServiceAccountNames to find the unused ones.
func existingServiceAccountNames(ctx context.Context, clientset kubernetes.Interface, namespace string) (sets.Set[string], error) {
	serviceAccounts, err := clientset.CoreV1().ServiceAccounts(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	names := sets.New[string]()
	for _, serviceAccount := range serviceAccounts.Items {
		names.Insert(serviceAccount.Name)
	}
	return names, nil
}

func retrieveServiceAccountNames(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options) ([]string, []ResourceInfo, error) {
	serviceaccounts, err := clientset.CoreV1().ServiceAccounts(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, nil, err
	}
	names := make([]string, 0, len(serviceaccounts.Items))
	var unusedServiceAccountNames []ResourceInfo

	for _, serviceaccount := range serviceaccounts.Items {
		if pass, _ := filter.SetObject(&serviceaccount).Run(filterOpts); pass {
			continue
		}

		// Skip resources with ownerReferences if the general flag is set
		if filterOpts.IgnoreOwnerReferences && len(serviceaccount.OwnerReferences) > 0 {
			continue
		}

		if CheckFinalizers(serviceaccount.Finalizers, serviceaccount.DeletionTimestamp) {
			unusedServiceAccountNames = append(unusedServiceAccountNames, ResourceInfo{Name: serviceaccount.Name, Reason: pendingDeletionReason})
			continue
		}

		if serviceaccount.Labels["kor/used"] == "false" {
			unusedServiceAccountNames = append(unusedServiceAccountNames, ResourceInfo{Name: serviceaccount.Name, Reason: "Marked with unused label"})
			continue
		}

		names = append(names, serviceaccount.Name)
	}
	return names, unusedServiceAccountNames, nil
}

func processNamespaceSA(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]ResourceInfo, error) {
	usedServiceAccounts, roleServiceAccounts, clusterRoleServiceAccounts, err := retrieveUsedSA(filterOpts.RequestContext(), clientset, namespace)
	if err != nil {
		return nil, err
	}
	config, err := unmarshalConfig(serviceAccountsConfig)
	if err != nil {
		return nil, err
	}

	usedServiceAccounts = RemoveDuplicatesAndSort(usedServiceAccounts)
	roleServiceAccounts = RemoveDuplicatesAndSort(roleServiceAccounts)
	clusterRoleServiceAccounts = RemoveDuplicatesAndSort(clusterRoleServiceAccounts)

	usedServiceAccounts = append(append(usedServiceAccounts, roleServiceAccounts...), clusterRoleServiceAccounts...)

	serviceAccountNames, unusedServiceAccountNames, err := retrieveServiceAccountNames(clientset, namespace, filterOpts)
	if err != nil {
		return nil, err
	}

	var unusedServiceAccounts []ResourceInfo

	for _, name := range CalculateResourceDifference(usedServiceAccounts, serviceAccountNames) {
		exceptionFound, err := isResourceException(name, namespace, config.ExceptionServiceAccounts)
		if err != nil {
			return nil, err
		}

		if exceptionFound {
			continue
		}
		reason := "ServiceAccount is not in use"
		unusedServiceAccounts = append(unusedServiceAccounts, ResourceInfo{Name: name, Reason: reason})
	}

	unusedServiceAccounts = append(unusedServiceAccounts, unusedServiceAccountNames...)
	if opts.DeleteFlag {
		if unusedServiceAccounts, err = DeleteResource(filterOpts.RequestContext(), unusedServiceAccounts, clientset, namespace, "ServiceAccount", opts.NoInteractive); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to delete Serviceaccount %s in namespace %s: %v\n", unusedServiceAccounts, namespace, err)
		}
	}
	return unusedServiceAccounts, nil
}

func GetUnusedServiceAccounts(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	resources := make(map[string]map[string][]ResourceInfo)
	for _, namespace := range filterOpts.Namespaces(clientset) {
		diff, err := processNamespaceSA(clientset, namespace, filterOpts, opts)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to process namespace %s: %v\n", namespace, err)
			continue
		}
		switch opts.GroupBy {
		case "namespace":
			resources[namespace] = make(map[string][]ResourceInfo)
			resources[namespace]["ServiceAccount"] = diff
		case "resource":
			appendResources(resources, "ServiceAccount", namespace, diff)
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

	unusedServiceAccounts, err := unusedResourceFormatter(outputFormat, outputBuffer, opts, jsonResponse)
	if err != nil {
		fmt.Printf("err: %v\n", err)
	}

	return unusedServiceAccounts, nil
}
