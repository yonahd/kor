package kor

import (
	"context"

	v1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kinds"
)

const noPodAppliedReason = "NetworkPolicy applies to 0 Pods"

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

func processNamespaceNetworkPolicies(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]ResourceInfo, error) {
	netpolList, err := clientset.NetworkingV1().NetworkPolicies(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	unused, err := findUnused(netpolList.Items, commonChecks{filterOpts: filterOpts}, func(netpol *networkingv1.NetworkPolicy) (string, bool, error) {
		pods, err := retrievePodsForSelector(filterOpts.RequestContext(), clientset, namespace, &netpol.Spec.PodSelector)
		if err != nil {
			return "", false, err
		}

		// A NetworkPolicy isolates its selected Pods even when no Pods match its rule peers.
		if len(pods) == 0 {
			return noPodAppliedReason, true, nil
		}

		return "", false, nil
	})
	if err != nil {
		return nil, err
	}

	return deleteUnused(kinds.NetworkPolicy, unused, clientset, namespace, filterOpts, opts), nil
}

func GetUnusedNetworkPolicies(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return getUnusedNamespaced(kinds.NetworkPolicy, processNamespaceNetworkPolicies, filterOpts, clientset, outputFormat, opts)
}
