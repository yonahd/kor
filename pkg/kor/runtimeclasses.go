package kor

import (
	"context"
	"fmt"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kinds"
)

func retrieveUsedRuntimeClasses(ctx context.Context, clientset kubernetes.Interface) ([]string, error) {
	pods, err := listPodsAndTemplatePods(ctx, clientset, metav1.NamespaceAll)
	if err != nil {
		return nil, fmt.Errorf("failed to list Pods: %v", err)
	}

	var usedRuntimeClasses []string
	for _, pod := range pods {
		if pod.Spec.RuntimeClassName != nil && *pod.Spec.RuntimeClassName != "" {
			usedRuntimeClasses = append(usedRuntimeClasses, *pod.Spec.RuntimeClassName)
		}
	}

	return usedRuntimeClasses, nil
}

func processRuntimeClasses(clientset kubernetes.Interface, filterOpts *filters.Options) ([]ResourceInfo, error) {
	rcs, err := clientset.NodeV1().RuntimeClasses().List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	runtimeClassNames, unusedRuntimeClasses, err := splitCandidates(rcs.Items, commonChecks{filterOpts: filterOpts})
	if err != nil {
		return nil, err
	}

	usedRuntimeClasses, err := retrieveUsedRuntimeClasses(filterOpts.RequestContext(), clientset)
	if err != nil {
		return nil, err
	}

	return append(unusedRuntimeClasses, unreferenced(usedRuntimeClasses, runtimeClassNames, "RuntimeClass is not used by any Pod or workload")...), nil
}

func GetUnusedRuntimeClasses(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return getUnusedClusterScoped(kinds.RuntimeClass, processRuntimeClasses, filterOpts, clientset, outputFormat, opts)
}
