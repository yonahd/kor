package kor

import (
	"context"
	"slices"

	autoscalingv2 "k8s.io/api/autoscaling/v2"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kinds"
)

func getDeploymentNames(ctx context.Context, clientset kubernetes.Interface, namespace string) ([]string, error) {
	deployments, err := clientset.AppsV1().Deployments(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(deployments.Items))
	for _, deployment := range deployments.Items {
		names = append(names, deployment.Name)
	}
	return names, nil
}

func getStatefulSetNames(ctx context.Context, clientset kubernetes.Interface, namespace string) ([]string, error) {
	statefulSets, err := clientset.AppsV1().StatefulSets(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(statefulSets.Items))
	for _, statefulSet := range statefulSets.Items {
		names = append(names, statefulSet.Name)
	}
	return names, nil
}

func processNamespaceHPAs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]ResourceInfo, error) {
	deploymentNames, err := getDeploymentNames(filterOpts.RequestContext(), clientset, namespace)
	if err != nil {
		return nil, err
	}

	statefulSetNames, err := getStatefulSetNames(filterOpts.RequestContext(), clientset, namespace)
	if err != nil {
		return nil, err
	}

	hpas, err := clientset.AutoscalingV2().HorizontalPodAutoscalers(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	unused, err := findUnused(hpas.Items, commonChecks{filterOpts: filterOpts}, func(hpa *autoscalingv2.HorizontalPodAutoscaler) (string, bool, error) {
		switch hpa.Spec.ScaleTargetRef.Kind {
		case string(kinds.Deployment):
			return "Scale target Deployment does not exist", !slices.Contains(deploymentNames, hpa.Spec.ScaleTargetRef.Name), nil
		case string(kinds.StatefulSet):
			return "Scale target StatefulSet does not exist", !slices.Contains(statefulSetNames, hpa.Spec.ScaleTargetRef.Name), nil
		default:
			return "", false, nil
		}
	})
	if err != nil {
		return nil, err
	}

	return deleteUnused(kinds.HorizontalPodAutoscaler, unused, clientset, namespace, filterOpts, opts), nil
}

func GetUnusedHPAs(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return getUnusedNamespaced(kinds.HorizontalPodAutoscaler, processNamespaceHPAs, filterOpts, clientset, outputFormat, opts)
}
