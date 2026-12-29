package kor

import (
	"bytes"
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"sync"

	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

//go:embed exceptions/serviceaccounts/serviceaccounts.json
var serviceAccountsConfig []byte

// retrieveBoundServiceAccounts returns, by namespace, the ServiceAccounts that RoleBindings and
// ClusterRoleBindings refer to. A RoleBinding can refer to a ServiceAccount of another namespace,
// so the bindings are listed once for all namespaces.
func retrieveBoundServiceAccounts(ctx context.Context, clientset kubernetes.Interface) (map[string][]string, error) {
	roleBindings, err := clientset.RbacV1().RoleBindings("").List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list role bindings: %v", err)
	}

	clusterRoleBindings, err := clientset.RbacV1().ClusterRoleBindings().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list cluster role bindings: %v", err)
	}

	serviceAccounts := make(map[string][]string)
	addSubjects := func(subjects []rbacv1.Subject, bindingNamespace string) {
		for _, subject := range subjects {
			if subject.Kind != "ServiceAccount" {
				continue
			}
			// A subject without a namespace refers to the namespace of the RoleBinding
			namespace := cmp.Or(subject.Namespace, bindingNamespace)
			serviceAccounts[namespace] = append(serviceAccounts[namespace], subject.Name)
		}
	}

	for _, rb := range roleBindings.Items {
		if filters.KorLabelFilter(&rb, &filters.Options{}) {
			continue
		}
		addSubjects(rb.Subjects, rb.Namespace)
	}
	for _, crb := range clusterRoleBindings.Items {
		if filters.KorLabelFilter(&crb, &filters.Options{}) {
			continue
		}
		addSubjects(crb.Subjects, "")
	}

	return serviceAccounts, nil
}

// boundServiceAccountsOnce lists the RoleBindings and ClusterRoleBindings on the first call of the
// returned function only, so that the ServiceAccount checks of all namespaces share the result.
func boundServiceAccountsOnce(ctx context.Context, clientset kubernetes.Interface) func() (map[string][]string, error) {
	return sync.OnceValues(func() (map[string][]string, error) {
		return retrieveBoundServiceAccounts(ctx, clientset)
	})
}

func retrieveUsedSA(ctx context.Context, clientset kubernetes.Interface, namespace string) ([]string, error) {

	var podServiceAccounts []string

	pods, err := clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	// Extract service account names from pods
	for _, pod := range pods.Items {
		if pod.Spec.ServiceAccountName != "" {
			podServiceAccounts = append(podServiceAccounts, pod.Spec.ServiceAccountName)
		}
	}

	return podServiceAccounts, nil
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

// processNamespaceSA reports the unused ServiceAccounts of namespace. boundServiceAccounts are the
// ServiceAccounts of namespace that a RoleBinding or ClusterRoleBinding refers to, see
// retrieveBoundServiceAccounts.
func processNamespaceSA(clientset kubernetes.Interface, namespace string, boundServiceAccounts []string, filterOpts *filters.Options, opts common.Opts) ([]ResourceInfo, error) {
	usedServiceAccounts, err := retrieveUsedSA(filterOpts.RequestContext(), clientset, namespace)
	if err != nil {
		return nil, err
	}
	config, err := unmarshalConfig(serviceAccountsConfig)
	if err != nil {
		return nil, err
	}

	usedServiceAccounts = RemoveDuplicatesAndSort(append(usedServiceAccounts, boundServiceAccounts...))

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
	boundServiceAccounts, err := retrieveBoundServiceAccounts(filterOpts.RequestContext(), clientset)
	if err != nil {
		return "", err
	}
	for _, namespace := range filterOpts.Namespaces(clientset) {
		diff, err := processNamespaceSA(clientset, namespace, boundServiceAccounts[namespace], filterOpts, opts)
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
