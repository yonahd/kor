package resources

import (
	"context"
	_ "embed"

	policyv1 "k8s.io/api/policy/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	labels "k8s.io/apimachinery/pkg/labels"
	"k8s.io/client-go/kubernetes"
	_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
)

//go:embed exceptions/pdbs/pdbs.json
var pdbsConfig []byte

func processNamespacePdbs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]core.ResourceInfo, error) {
	pdbs, err := clientset.PolicyV1().PodDisruptionBudgets(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	config, err := core.UnmarshalConfig(pdbsConfig)
	if err != nil {
		return nil, err
	}

	unused, err := core.FindUnused(pdbs.Items, core.CommonChecks{FilterOpts: filterOpts, Exceptions: config.ExceptionPdbs, ExceptionsFirst: true}, func(pdb *policyv1.PodDisruptionBudget) (string, bool, error) {
		selector := pdb.Spec.Selector

		// In policy/v1 a nil selector matches no pods, while an empty one matches all of them
		if selector == nil {
			return "Pdb has no selector, so it matches no pods", true, nil
		}

		// Validate empty selector
		if len(selector.MatchLabels) == 0 && len(selector.MatchExpressions) == 0 {
			hasRunningPods, err := validateRunningPods(filterOpts.RequestContext(), clientset, namespace)
			return "Pdb matches every pod (empty selector) but 0 pods run", !hasRunningPods, err
		}

		hasMatchingTemplates, err := validateMatchingTemplates(filterOpts.RequestContext(), clientset, namespace, selector)
		if err != nil {
			return "", false, err
		}

		hasMatchingWorkloads, err := validateMatchingWorkloads(filterOpts.RequestContext(), clientset, namespace, selector)
		if err != nil {
			return "", false, err
		}

		return "Pdb is not referencing any deployments, statefulsets or pods", !hasMatchingTemplates && !hasMatchingWorkloads, nil
	})
	if err != nil {
		return nil, err
	}

	return core.DeleteUnused("Pdb", unused, clientset, namespace, filterOpts, opts), nil
}

func validateRunningPods(ctx context.Context, clientset kubernetes.Interface, namespace string) (bool, error) {
	pods, err := clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{
		FieldSelector: "status.phase=Running",
	})
	if err != nil {
		return false, err
	}

	// Field status.phase=Running can still reference Terminating pods
	// Return true if at least one pod is running
	for _, pod := range pods.Items {
		if pod.DeletionTimestamp == nil {
			return true, nil
		}
	}

	return false, nil
}

func validateMatchingTemplates(ctx context.Context, clientset kubernetes.Interface, namespace string, selector *metav1.LabelSelector) (bool, error) {
	labelSelector, err := metav1.LabelSelectorAsSelector(selector)
	if err != nil {
		return false, err
	}

	deployments, err := clientset.AppsV1().Deployments(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return false, err
	}

	for _, deployment := range deployments.Items {
		deploymentLabels := labels.Set(deployment.Spec.Template.Labels)
		if labelSelector.Matches(deploymentLabels) {
			return true, nil
		}
	}

	statefulSets, err := clientset.AppsV1().StatefulSets(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return false, err
	}

	for _, statefulSet := range statefulSets.Items {
		statefulSetLabels := labels.Set(statefulSet.Spec.Template.Labels)
		if labelSelector.Matches(statefulSetLabels) {
			return true, nil
		}
	}

	return false, nil
}

func validateMatchingWorkloads(ctx context.Context, clientset kubernetes.Interface, namespace string, selector *metav1.LabelSelector) (bool, error) {
	pods, err := clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{
		LabelSelector: metav1.FormatLabelSelector(selector),
	})
	if err != nil {
		return false, err
	}
	if len(pods.Items) > 0 {
		return true, nil
	}

	return false, nil
}

func GetUnusedPdbs(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return core.GetUnusedNamespaced("Pdb", processNamespacePdbs, filterOpts, clientset, outputFormat, opts)
}
