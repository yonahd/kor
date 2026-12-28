package resources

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
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
)

//go:embed exceptions/priorityclasses/priorityclasses.json
var priorityClassesConfig []byte

func retrieveUsedPriorityClasses(ctx context.Context, clientset kubernetes.Interface) ([]string, error) {
	pods, err := clientset.CoreV1().Pods("").List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list Pods: %v", err)
	}

	var usedPriorityClasses []string

	// Iterate through each Pod and check for PriorityClass usage
	for _, pod := range pods.Items {
		if pod.Spec.PriorityClassName != "" {
			usedPriorityClasses = append(usedPriorityClasses, pod.Spec.PriorityClassName)
		}
	}

	return usedPriorityClasses, nil
}

func processPriorityClasses(clientset kubernetes.Interface, filterOpts *filters.Options) ([]core.ResourceInfo, error) {
	pcs, err := clientset.SchedulingV1().PriorityClasses().List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	config, err := core.UnmarshalConfig(priorityClassesConfig)
	if err != nil {
		return nil, err
	}

	// Skip global default PriorityClasses as they are used by pods without explicit priority class
	items := slices.DeleteFunc(pcs.Items, func(pc schedulingv1.PriorityClass) bool { return pc.GlobalDefault })

	priorityClassNames, unusedPriorityClasses, err := core.SplitCandidates(items, core.CommonChecks{FilterOpts: filterOpts, Exceptions: config.ExceptionPriorityClasses})
	if err != nil {
		return nil, err
	}

	usedPriorityClasses, err := retrieveUsedPriorityClasses(filterOpts.RequestContext(), clientset)
	if err != nil {
		return nil, err
	}

	return append(unusedPriorityClasses, core.Unreferenced(usedPriorityClasses, priorityClassNames, "Not in Use")...), nil
}

func GetUnusedPriorityClasses(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return core.GetUnusedClusterScoped("PriorityClass", processPriorityClasses, filterOpts, clientset, outputFormat, opts)
}
