package kor

import (
	"context"
	_ "embed"
	"fmt"
	"slices"

	schedulingv1 "k8s.io/api/scheduling/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kinds"
)

//go:embed exceptions/priorityclasses/priorityclasses.json
var priorityClassesConfig []byte

func retrieveUsedPriorityClasses(ctx context.Context, clientset kubernetes.Interface) ([]string, error) {
	pods, err := listPodsAndTemplatePods(ctx, clientset, metav1.NamespaceAll)
	if err != nil {
		return nil, fmt.Errorf("failed to list Pods: %v", err)
	}

	var usedPriorityClasses []string

	// Iterate through each Pod and check for PriorityClass usage
	for _, pod := range pods {
		if pod.Spec.PriorityClassName != "" {
			usedPriorityClasses = append(usedPriorityClasses, pod.Spec.PriorityClassName)
		}
	}

	return usedPriorityClasses, nil
}

func processPriorityClasses(clientset kubernetes.Interface, filterOpts *filters.Options) ([]ResourceInfo, error) {
	pcs, err := clientset.SchedulingV1().PriorityClasses().List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	config, err := unmarshalConfig(priorityClassesConfig)
	if err != nil {
		return nil, err
	}

	// Skip global default PriorityClasses as they are used by Pods without explicit PriorityClass
	items := slices.DeleteFunc(pcs.Items, func(pc schedulingv1.PriorityClass) bool { return pc.GlobalDefault })

	priorityClassNames, unusedPriorityClasses, err := splitCandidates(items, commonChecks{filterOpts: filterOpts, exceptions: config.ExceptionPriorityClasses})
	if err != nil {
		return nil, err
	}

	usedPriorityClasses, err := retrieveUsedPriorityClasses(filterOpts.RequestContext(), clientset)
	if err != nil {
		return nil, err
	}

	return append(unusedPriorityClasses, unreferenced(usedPriorityClasses, priorityClassNames, "Not in Use")...), nil
}

func GetUnusedPriorityClasses(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return getUnusedClusterScoped(kinds.PriorityClass, processPriorityClasses, filterOpts, clientset, outputFormat, opts)
}
