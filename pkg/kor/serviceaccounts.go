package kor

import (
	"cmp"
	"context"
	_ "embed"
	"fmt"
	"sync"

	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kinds"
)

//go:embed exceptions/serviceaccounts/serviceaccounts.json
var serviceAccountsConfig []byte

// retrieveBoundServiceAccounts returns, by namespace, the ServiceAccounts that RoleBindings and
// ClusterRoleBindings refer to. A RoleBinding can refer to a ServiceAccount of another namespace,
// so the bindings are listed once for all namespaces.
func retrieveBoundServiceAccounts(ctx context.Context, clientset kubernetes.Interface) (map[string][]string, error) {
	roleBindings, err := clientset.RbacV1().RoleBindings("").List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list RoleBindings: %v", err)
	}

	clusterRoleBindings, err := clientset.RbacV1().ClusterRoleBindings().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list ClusterRoleBindings: %v", err)
	}

	serviceAccounts := make(map[string][]string)
	addSubjects := func(subjects []rbacv1.Subject, bindingNamespace string) {
		for _, subject := range subjects {
			if subject.Kind != string(kinds.ServiceAccount) {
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

func retrieveUsedServiceAccounts(ctx context.Context, clientset kubernetes.Interface, namespace string) ([]string, error) {

	var podServiceAccounts []string

	pods, err := listPodsAndTemplatePods(ctx, clientset, namespace)
	if err != nil {
		return nil, err
	}

	// Extract ServiceAccount names from Pods
	for _, pod := range pods {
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
	serviceAccounts, err := clientset.CoreV1().ServiceAccounts(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, nil, err
	}

	config, err := unmarshalConfig(serviceAccountsConfig)
	if err != nil {
		return nil, nil, err
	}

	return splitCandidates(serviceAccounts.Items, commonChecks{filterOpts: filterOpts, exceptions: config.ExceptionServiceAccounts})
}

// processNamespaceServiceAccounts reports the unused ServiceAccounts of namespace. boundServiceAccounts are the
// ServiceAccounts of namespace that a RoleBinding or ClusterRoleBinding refers to, see
// retrieveBoundServiceAccounts.
func processNamespaceServiceAccounts(clientset kubernetes.Interface, namespace string, boundServiceAccounts []string, filterOpts *filters.Options, opts common.Opts) ([]ResourceInfo, error) {
	usedServiceAccounts, err := retrieveUsedServiceAccounts(filterOpts.RequestContext(), clientset, namespace)
	if err != nil {
		return nil, err
	}

	usedServiceAccounts = RemoveDuplicatesAndSort(append(usedServiceAccounts, boundServiceAccounts...))

	serviceAccountNames, unusedServiceAccountNames, err := retrieveServiceAccountNames(clientset, namespace, filterOpts)
	if err != nil {
		return nil, err
	}

	unusedServiceAccounts := unreferenced(usedServiceAccounts, serviceAccountNames, "ServiceAccount is not in use")
	unusedServiceAccounts = append(unusedServiceAccounts, unusedServiceAccountNames...)

	return deleteUnused(kinds.ServiceAccount, unusedServiceAccounts, clientset, namespace, filterOpts, opts), nil
}

func GetUnusedServiceAccounts(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	boundServiceAccounts, err := retrieveBoundServiceAccounts(filterOpts.RequestContext(), clientset)
	if err != nil {
		return "", err
	}
	scan := func(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]ResourceInfo, error) {
		return processNamespaceServiceAccounts(clientset, namespace, boundServiceAccounts[namespace], filterOpts, opts)
	}
	return getUnusedNamespaced(kinds.ServiceAccount, scan, filterOpts, clientset, outputFormat, opts)
}
