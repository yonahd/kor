package kor

import (
	"context"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

// listPodsAndCronJobPods returns the Pods of namespace, followed by one unnamed Pod for the Pod
// template of each CronJob. A CronJob has no Pods before its first run, or when its finished Jobs
// have been removed, but the next run still needs the resources that the template refers to.
// Without access to CronJobs only the Pods are returned.
func listPodsAndCronJobPods(ctx context.Context, clientset kubernetes.Interface, namespace string) ([]corev1.Pod, error) {
	podList, err := clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}

	cronJobs, err := clientset.BatchV1().CronJobs(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		if apierrors.IsForbidden(err) {
			return podList.Items, nil
		}
		return nil, fmt.Errorf("failed to list CronJobs: %w", err)
	}

	pods := podList.Items
	for _, cronJob := range cronJobs.Items {
		pods = append(pods, corev1.Pod{Spec: cronJob.Spec.JobTemplate.Spec.Template.Spec})
	}
	return pods, nil
}
