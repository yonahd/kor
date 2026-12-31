package kor

import (
	"slices"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kinds"
)

// isCrashLooping reports whether a container of the Pod is in CrashLoopBackOff. The kubelet
// sets it as the waiting reason of the container, while the Pod stays Running or Pending.
func isCrashLooping(pod *corev1.Pod) bool {
	for _, status := range slices.Concat(pod.Status.InitContainerStatuses, pod.Status.ContainerStatuses) {
		if status.State.Waiting != nil && status.State.Waiting.Reason == "CrashLoopBackOff" {
			return true
		}
	}
	return false
}

func processNamespacePods(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]ResourceInfo, error) {
	podsList, err := clientset.CoreV1().Pods(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	unused, err := findUnused(podsList.Items, commonChecks{filterOpts: filterOpts}, func(pod *corev1.Pod) (string, bool, error) {
		if pod.Status.Phase == corev1.PodFailed && pod.Status.Reason == "Evicted" {
			return "Pod is evicted", true, nil
		}

		if isCrashLooping(pod) {
			return "Pod is in CrashLoopBackOff", true, nil
		}

		return "", false, nil
	})
	if err != nil {
		return nil, err
	}

	return deleteUnused(kinds.Pod, unused, clientset, namespace, filterOpts, opts), nil
}

func GetUnusedPods(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return getUnusedNamespaced(kinds.Pod, processNamespacePods, filterOpts, clientset, outputFormat, opts)
}
