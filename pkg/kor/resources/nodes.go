package resources

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/duration"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
)

func processNodes(clientset kubernetes.Interface, filterOpts *filters.Options, opts common.Opts) ([]core.ResourceInfo, error) {
	ctx := filterOpts.RequestContext()
	nodes, err := clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	pods, err := clientset.CoreV1().Pods(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list Pods: %w", err)
	}
	occupiedNodes := sets.New[string]()
	for _, pod := range pods.Items {
		if pod.Spec.NodeName == "" || pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed {
			continue
		}
		if _, mirror := pod.Annotations[corev1.MirrorPodAnnotationKey]; mirror {
			continue
		}
		if slices.ContainsFunc(pod.OwnerReferences, func(owner metav1.OwnerReference) bool {
			return owner.Kind == "DaemonSet" && strings.HasPrefix(owner.APIVersion, "apps/")
		}) {
			continue
		}
		occupiedNodes.Insert(pod.Spec.NodeName)
	}

	now := time.Now()
	checks := core.CommonChecks{FilterOpts: filterOpts, IgnoreFinalizers: true}
	return core.FindUnused(nodes.Items, checks, func(node *corev1.Node) (string, bool, error) {
		_, controlPlane := node.Labels["node-role.kubernetes.io/control-plane"]
		_, master := node.Labels["node-role.kubernetes.io/master"]
		_, etcd := node.Labels["node-role.kubernetes.io/etcd"]
		_, legacyControlPlane := node.Labels["node-role.kubernetes.io/controlplane"]
		if controlPlane || master || etcd || legacyControlPlane || occupiedNodes.Has(node.Name) {
			return "", false, nil
		}
		reason := nodeReadinessReason(*node, now, opts.NotReadyThreshold)
		if reason == "" {
			return "", false, nil
		}
		if node.Spec.Unschedulable {
			reason += " (cordoned)"
		}
		return reason, true, nil
	})
}

func nodeReadinessReason(node corev1.Node, now time.Time, threshold time.Duration) string {
	since := node.CreationTimestamp.Time
	for _, condition := range node.Status.Conditions {
		if condition.Type != corev1.NodeReady {
			continue
		}
		switch condition.Status {
		case corev1.ConditionTrue:
			return "No workload pods"
		case corev1.ConditionFalse, corev1.ConditionUnknown:
			if condition.LastTransitionTime.IsZero() {
				return ""
			}
			since = condition.LastTransitionTime.Time
		default:
			return ""
		}
		break
	}
	elapsed := now.Sub(since)
	if elapsed <= threshold {
		return ""
	}
	return fmt.Sprintf("NotReady for %s, no workload pods", duration.HumanDuration(elapsed))
}

func GetUnusedNodes(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	diff, err := processNodes(clientset, filterOpts, opts)
	if err != nil {
		return "", fmt.Errorf("failed to process Nodes: %w", err)
	}
	if opts.DeleteFlag && len(diff) > 0 {
		fmt.Fprintln(os.Stderr, "Deleting Node is not supported, leaving the entries as reported")
	}
	resources := make(map[string]map[string][]core.ResourceInfo)
	core.GroupResources(resources, "Node", "", diff, opts)
	return core.RenderResources(resources, outputFormat, opts)
}
