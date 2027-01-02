package kor

import (
	"fmt"
	"slices"

	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kinds"
)

func processIngressClasses(clientset kubernetes.Interface, filterOpts *filters.Options) ([]ResourceInfo, error) {
	classes, err := clientset.NetworkingV1().IngressClasses().List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	// Skip default IngressClasses as they are used by Ingresses without an explicit IngressClass
	items := slices.DeleteFunc(classes.Items, func(ic networkingv1.IngressClass) bool {
		return ic.Annotations["ingressclass.kubernetes.io/is-default-class"] == "true"
	})

	candidates, unused, err := splitCandidates(items, commonChecks{filterOpts: filterOpts})
	if err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		return unused, nil
	}

	ingresses, err := clientset.NetworkingV1().Ingresses(metav1.NamespaceAll).List(filterOpts.RequestContext(), metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to list Ingresses: %w", err)
	}

	var used []string
	for _, ingress := range ingresses.Items {
		if ingress.Spec.IngressClassName != nil && *ingress.Spec.IngressClassName != "" {
			used = append(used, *ingress.Spec.IngressClassName)
		}
		if legacy := ingress.Annotations["kubernetes.io/ingress.class"]; legacy != "" {
			used = append(used, legacy)
		}
	}

	return append(unused, unreferenced(used, candidates, "IngressClass is not used by any Ingress")...), nil
}

func GetUnusedIngressClasses(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return getUnusedClusterScoped(kinds.IngressClass, processIngressClasses, filterOpts, clientset, outputFormat, opts)
}
