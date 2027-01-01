package kor

import (
	"fmt"
	"os"
	"slices"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kinds"
)

var VpaGVR = schema.GroupVersionResource{
	Group:    "autoscaling.k8s.io",
	Version:  "v1",
	Resource: "verticalpodautoscalers",
}

func isVpaSupported(clientset kubernetes.Interface) bool {
	resources, err := clientset.Discovery().ServerResourcesForGroupVersion("autoscaling.k8s.io/v1")
	if err != nil {
		return false
	}
	return resources != nil
}

func getVpaScaleTargetRef(vpa *unstructured.Unstructured) (kind, name string, err error) {
	targetRef, found, err := unstructured.NestedMap(vpa.Object, "spec", "targetRef")
	if err != nil {
		return "", "", err
	}
	if !found {
		return "", "", fmt.Errorf("VPA %s has no spec.targetRef", vpa.GetName())
	}
	kind, _ = targetRef["kind"].(string)
	name, _ = targetRef["name"].(string)
	if kind == "" || name == "" {
		return "", "", fmt.Errorf("VPA %s has incomplete spec.targetRef", vpa.GetName())
	}
	return kind, name, nil
}

func processNamespaceVPAs(clientset kubernetes.Interface, dynamicClient dynamic.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]ResourceInfo, error) {
	ctx := filterOpts.RequestContext()
	deploymentNames, err := getDeploymentNames(ctx, clientset, namespace)
	if err != nil {
		return nil, err
	}

	statefulSetNames, err := getStatefulSetNames(ctx, clientset, namespace)
	if err != nil {
		return nil, err
	}

	vpas, err := dynamicClient.Resource(VpaGVR).Namespace(namespace).List(ctx, metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	unused, err := findUnused(vpas.Items, commonChecks{filterOpts: filterOpts}, func(vpa *unstructured.Unstructured) (string, bool, error) {
		kind, name, err := getVpaScaleTargetRef(vpa)
		if err != nil {
			return "", false, nil
		}

		switch kind {
		case string(kinds.Deployment):
			return "Scale target Deployment does not exist", !slices.Contains(deploymentNames, name), nil
		case string(kinds.StatefulSet):
			return "Scale target StatefulSet does not exist", !slices.Contains(statefulSetNames, name), nil
		default:
			return "", false, nil
		}
	})
	if err != nil {
		return nil, err
	}

	if opts.DeleteFlag {
		unused, err = DeleteDynamicResource(ctx, unused, dynamicClient, namespace, VpaGVR, opts.NoInteractive)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to delete %s %s in namespace %s: %v\n", kinds.VerticalPodAutoscaler.DisplayName(), unused, namespace, err)
		}
	}
	return unused, nil
}

func GetUnusedVPAs(filterOpts *filters.Options, clientset kubernetes.Interface, dynamicClient dynamic.Interface, outputFormat string, opts common.Opts) (string, error) {
	resources := make(map[string]map[string][]ResourceInfo)

	if !isVpaSupported(clientset) {
		return formatResources(resources, outputFormat, opts)
	}

	for _, namespace := range filterOpts.Namespaces(clientset) {
		diff, err := processNamespaceVPAs(clientset, dynamicClient, namespace, filterOpts, opts)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to process namespace %s: %v\n", namespace, err)
			continue
		}
		switch opts.GroupBy {
		case "namespace":
			resources[namespace] = make(map[string][]ResourceInfo)
			resources[namespace][kinds.VerticalPodAutoscaler.ResultName()] = diff
		case "resource":
			appendResources(resources, kinds.VerticalPodAutoscaler.ResultName(), namespace, diff)
		}
	}

	return formatResources(resources, outputFormat, opts)
}
