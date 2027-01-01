package kor

import (
	"context"
	"fmt"
	"slices"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/kinds"
)

// listPodsAndTemplatePods returns the Pods of namespace, followed by the result of
// listTemplatePods.
func listPodsAndTemplatePods(ctx context.Context, clientset kubernetes.Interface, namespace string) ([]corev1.Pod, error) {
	podList, err := clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	templatePods, err := listTemplatePods(ctx, clientset, namespace)
	if err != nil {
		return nil, err
	}

	return append(podList.Items, templatePods...), nil
}

// listTemplatePods returns one unnamed Pod for the Pod template of each Deployment, StatefulSet,
// DaemonSet, Job and CronJob in namespace. A workload scaled to zero, or a CronJob before its first
// run or after its finished Jobs are removed, has no Pods but still needs the resources that its
// template refers to. Without access to a kind only that kind is skipped.
func listTemplatePods(ctx context.Context, clientset kubernetes.Interface, namespace string) ([]corev1.Pod, error) {
	var pods []corev1.Pod

	if deployments, err := clientset.AppsV1().Deployments(namespace).List(ctx, metav1.ListOptions{}); err == nil {
		for _, deployment := range deployments.Items {
			pods = append(pods, corev1.Pod{Spec: deployment.Spec.Template.Spec})
		}
	} else if !apierrors.IsForbidden(err) {
		return nil, fmt.Errorf("failed to list %s: %w", kinds.Deployment.Plural(), err)
	}

	if statefulSets, err := clientset.AppsV1().StatefulSets(namespace).List(ctx, metav1.ListOptions{}); err == nil {
		for _, statefulSet := range statefulSets.Items {
			spec := statefulSet.Spec.Template.Spec
			// A claim template takes precedence over a volume of the same name.
			spec.Volumes = slices.DeleteFunc(slices.Clone(spec.Volumes), func(volume corev1.Volume) bool {
				return slices.ContainsFunc(statefulSet.Spec.VolumeClaimTemplates, func(claim corev1.PersistentVolumeClaim) bool {
					return claim.Name == volume.Name
				})
			})
			pods = append(pods, corev1.Pod{Spec: spec})
		}
	} else if !apierrors.IsForbidden(err) {
		return nil, fmt.Errorf("failed to list %s: %w", kinds.StatefulSet.Plural(), err)
	}

	if daemonSets, err := clientset.AppsV1().DaemonSets(namespace).List(ctx, metav1.ListOptions{}); err == nil {
		for _, daemonSet := range daemonSets.Items {
			pods = append(pods, corev1.Pod{Spec: daemonSet.Spec.Template.Spec})
		}
	} else if !apierrors.IsForbidden(err) {
		return nil, fmt.Errorf("failed to list %s: %w", kinds.DaemonSet.Plural(), err)
	}

	if jobs, err := clientset.BatchV1().Jobs(namespace).List(ctx, metav1.ListOptions{}); err == nil {
		for _, job := range jobs.Items {
			pods = append(pods, corev1.Pod{Spec: job.Spec.Template.Spec})
		}
	} else if !apierrors.IsForbidden(err) {
		return nil, fmt.Errorf("failed to list %s: %w", kinds.Job.Plural(), err)
	}

	if cronJobs, err := clientset.BatchV1().CronJobs(namespace).List(ctx, metav1.ListOptions{}); err == nil {
		for _, cronJob := range cronJobs.Items {
			pods = append(pods, corev1.Pod{Spec: cronJob.Spec.JobTemplate.Spec.Template.Spec})
		}
	} else if !apierrors.IsForbidden(err) {
		return nil, fmt.Errorf("failed to list %s: %w", kinds.CronJob.Plural(), err)
	}

	return pods, nil
}
