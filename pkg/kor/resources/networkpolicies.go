package resources

import (
	"context"
	"slices"

	v1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
)

const (
	noPodAppliedReason        = "NetworkPolicy applies to 0 pods"
	noPodAppliedByRulesReason = "NetworkPolicy Ingress and Egress rules apply to 0 pods"
)

func retrievePodsForSelector(ctx context.Context, clientset kubernetes.Interface, namespace string, selector *metav1.LabelSelector) ([]v1.Pod, error) {
	labelSelector, err := metav1.LabelSelectorAsSelector(selector)
	if err != nil {
		return nil, err
	}
	podList, err := clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{
		LabelSelector: labelSelector.String(),
	})
	if err != nil {
		return nil, err
	}

	return podList.Items, nil
}

func isAnyPodMatchedInSources(ctx context.Context, clientset kubernetes.Interface, sources []networkingv1.NetworkPolicyPeer) (bool, error) {
	// If this field is empty or missing, this rule matches all pods
	if len(sources) == 0 {
		return true, nil
	}

	for _, netpolPeer := range sources {
		// If ipBlock is specified, assume the source is in use
		if netpolPeer.IPBlock != nil {
			return true, nil
		}

		labelSelector, err := metav1.LabelSelectorAsSelector(netpolPeer.NamespaceSelector)
		if err != nil {
			return false, err
		}

		nsList, err := clientset.CoreV1().Namespaces().List(ctx, metav1.ListOptions{
			LabelSelector: labelSelector.String(),
		})
		if err != nil {
			return false, err
		}

		for _, ns := range nsList.Items {
			podList, err := retrievePodsForSelector(ctx, clientset, ns.Name, netpolPeer.PodSelector)
			if err != nil {
				return false, err
			}

			if len(podList) > 0 {
				return true, nil
			}
		}
	}

	return false, nil
}

func isAnyIngressRuleUsed(ctx context.Context, clientset kubernetes.Interface, netpol networkingv1.NetworkPolicy) (bool, error) {
	// Deny all ingress traffic
	if len(netpol.Spec.Ingress) == 0 && slices.Contains(netpol.Spec.PolicyTypes, networkingv1.PolicyTypeIngress) {
		return true, nil
	}
	for _, ingressRule := range netpol.Spec.Ingress {
		podsMatched, err := isAnyPodMatchedInSources(ctx, clientset, ingressRule.From)
		if err != nil {
			return false, err
		}

		if podsMatched {
			return true, nil
		}
	}

	return false, nil
}

func isAnyEgressRuleUsed(ctx context.Context, clientset kubernetes.Interface, netpol networkingv1.NetworkPolicy) (bool, error) {
	// Deny all egress traffic
	if len(netpol.Spec.Egress) == 0 && slices.Contains(netpol.Spec.PolicyTypes, networkingv1.PolicyTypeEgress) {
		return true, nil
	}

	for _, egressRule := range netpol.Spec.Egress {
		podsMatched, err := isAnyPodMatchedInSources(ctx, clientset, egressRule.To)
		if err != nil {
			return false, err
		}

		if podsMatched {
			return true, nil
		}
	}

	return false, nil
}

func processNamespaceNetworkPolicies(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]core.ResourceInfo, error) {
	netpolList, err := clientset.NetworkingV1().NetworkPolicies(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	unused, err := core.FindUnused(netpolList.Items, core.CommonChecks{FilterOpts: filterOpts}, func(netpol *networkingv1.NetworkPolicy) (string, bool, error) {
		pods, err := retrievePodsForSelector(filterOpts.RequestContext(), clientset, namespace, &netpol.Spec.PodSelector)
		if err != nil {
			return "", false, err
		}

		if len(pods) == 0 {
			return noPodAppliedReason, true, nil
		}

		if used, err := isAnyIngressRuleUsed(filterOpts.RequestContext(), clientset, *netpol); err != nil || used {
			return "", false, err
		}

		if used, err := isAnyEgressRuleUsed(filterOpts.RequestContext(), clientset, *netpol); err != nil || used {
			return "", false, err
		}

		return noPodAppliedByRulesReason, true, nil
	})
	if err != nil {
		return nil, err
	}

	return core.DeleteUnused("NetworkPolicy", unused, clientset, namespace, filterOpts, opts), nil
}

func GetUnusedNetworkPolicies(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return core.GetUnusedNamespaced("NetworkPolicy", processNamespaceNetworkPolicies, filterOpts, clientset, outputFormat, opts)
}
