package resources

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
)

func processNamespacePods(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]core.ResourceInfo, error) {
	podsList, err := clientset.CoreV1().Pods(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	unused, err := core.FindUnused(podsList.Items, core.CommonChecks{FilterOpts: filterOpts}, func(pod *corev1.Pod) (string, bool, error) {
		if pod.Status.Phase != corev1.PodFailed {
			return "", false, nil
		}

		switch pod.Status.Reason {
		case "Evicted":
			return "Pod is evicted", true, nil
		case "CrashLoopBackOff":
			return "Pod is in CrashLoopBackOff", true, nil
		default:
			return "", false, nil
		}
	})
	if err != nil {
		return nil, err
	}

	return core.DeleteUnused("Pod", unused, clientset, namespace, filterOpts, opts), nil
}

func GetUnusedPods(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return core.GetUnusedNamespaced("Pod", processNamespacePods, filterOpts, clientset, outputFormat, opts)
}
