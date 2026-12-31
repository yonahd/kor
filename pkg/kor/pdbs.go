package kor

import (
	"context"
	_ "embed"

	policyv1 "k8s.io/api/policy/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	labels "k8s.io/apimachinery/pkg/labels"
	"k8s.io/client-go/kubernetes"
	_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kinds"
)

//go:embed exceptions/pdbs/pdbs.json
var pdbsConfig []byte

func processNamespacePDBs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]ResourceInfo, error) {
	pdbs, err := clientset.PolicyV1().PodDisruptionBudgets(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	config, err := unmarshalConfig(pdbsConfig)
	if err != nil {
		return nil, err
	}

	unused, err := findUnused(pdbs.Items, commonChecks{filterOpts: filterOpts, exceptions: config.ExceptionPDBs, exceptionsFirst: true}, func(pdb *policyv1.PodDisruptionBudget) (string, bool, error) {
		selector := pdb.Spec.Selector

		// In policy/v1 a nil selector matches no Pods, while an empty one matches all of them
		if selector == nil {
			return "PDB has no selector, so it matches no Pods", true, nil
		}

		// Validate empty selector
		if len(selector.MatchLabels) == 0 && len(selector.MatchExpressions) == 0 {
			hasRunningPods, err := validateRunningPods(filterOpts.RequestContext(), clientset, namespace)
			return "PDB matches every Pod (empty selector) but 0 Pods run", !hasRunningPods, err
		}

		hasMatchingTemplates, err := validateMatchingTemplates(filterOpts.RequestContext(), clientset, namespace, selector)
		if err != nil {
			return "", false, err
		}

		hasMatchingWorkloads, err := validateMatchingWorkloads(filterOpts.RequestContext(), clientset, namespace, selector)
		if err != nil {
			return "", false, err
		}

		return "PDB is not referencing any Deployments, StatefulSets or Pods", !hasMatchingTemplates && !hasMatchingWorkloads, nil
	})
	if err != nil {
		return nil, err
	}

	return deleteUnused(kinds.PodDisruptionBudget, unused, clientset, namespace, filterOpts, opts), nil
}

func validateRunningPods(ctx context.Context, clientset kubernetes.Interface, namespace string) (bool, error) {
	pods, err := clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{
		FieldSelector: "status.phase=Running",
	})
	if err != nil {
		return false, err
	}

	// Field status.phase=Running can still reference Terminating Pods
	// Return true if at least one Pod is running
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

func GetUnusedPDBs(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return getUnusedNamespaced(kinds.PodDisruptionBudget, processNamespacePDBs, filterOpts, clientset, outputFormat, opts)
}
