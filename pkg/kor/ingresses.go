package kor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"

	v1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

func validateServiceBackend(ctx context.Context, clientset kubernetes.Interface, namespace string, backend *v1.IngressBackend) bool {
	if backend.Service != nil {
		serviceName := backend.Service.Name

		if _, err := clientset.CoreV1().Services(namespace).Get(ctx, serviceName, metav1.GetOptions{}); err != nil {
			if isMissing(err) {
				return false
			}
			fmt.Fprintf(os.Stderr, "Warning: failed to get Service %s/%s, assuming it exists: %v\n", namespace, serviceName, err)
		}
	}
	return true
}

func retrieveUsedIngress(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options) ([]string, error) {
	ingresses, err := clientset.NetworkingV1().Ingresses(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	usedIngresses := []string{}

	for _, ingress := range ingresses.Items {
		if pass, _ := filter.SetObject(&ingress).Run(filterOpts); pass {
			continue
		}

		if ingress.Spec.DefaultBackend != nil && validateServiceBackend(filterOpts.RequestContext(), clientset, namespace, ingress.Spec.DefaultBackend) {
			usedIngresses = append(usedIngresses, ingress.Name)
			continue
		}

		used := ingress.Spec.DefaultBackend == nil
		for _, rule := range ingress.Spec.Rules {
			if rule.HTTP == nil {
				used = true
				break
			}
			for _, path := range rule.HTTP.Paths {
				used = validateServiceBackend(filterOpts.RequestContext(), clientset, namespace, &path.Backend)
				if used {
					break
				}
			}
			if used {
				break
			}
		}
		if used {
			usedIngresses = append(usedIngresses, ingress.Name)
		}
	}
	return usedIngresses, nil
}

func retrieveIngressNames(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options) ([]string, []ResourceInfo, error) {
	ingresses, err := clientset.NetworkingV1().Ingresses(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, nil, err
	}

	var unusedIngressNames []ResourceInfo
	names := make([]string, 0, len(ingresses.Items))

	for _, ingress := range ingresses.Items {
		if pass, _ := filter.SetObject(&ingress).Run(filterOpts); pass {
			continue
		}

		// Skip if resource has owner references and ignore flag is set
		if filterOpts.IgnoreOwnerReferences && len(ingress.OwnerReferences) > 0 {
			continue
		}

		if CheckFinalizers(ingress.Finalizers, ingress.DeletionTimestamp) {
			unusedIngressNames = append(unusedIngressNames, ResourceInfo{Name: ingress.Name, Reason: pendingDeletionReason})
			continue
		}

		if ingress.Labels["kor/used"] == "false" {
			unusedIngressNames = append(unusedIngressNames, ResourceInfo{Name: ingress.Name, Reason: "Marked with unused label"})
			continue
		}
		names = append(names, ingress.Name)
	}
	return names, unusedIngressNames, nil
}

func processNamespaceIngresses(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]ResourceInfo, error) {
	usedIngresses, err := retrieveUsedIngress(clientset, namespace, filterOpts)
	if err != nil {
		return nil, err
	}
	ingressNames, unusedIngressNames, err := retrieveIngressNames(clientset, namespace, filterOpts)
	if err != nil {
		return nil, err
	}

	var diff []ResourceInfo

	for _, name := range CalculateResourceDifference(usedIngresses, ingressNames) {
		reason := "Ingress does not have a valid backend service"
		diff = append(diff, ResourceInfo{Name: name, Reason: reason})
	}

	diff = append(diff, unusedIngressNames...)
	if opts.DeleteFlag {
		if diff, err = DeleteResource(filterOpts.RequestContext(), diff, clientset, namespace, "Ingress", opts.NoInteractive); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to delete Ingress %s in namespace %s: %v\n", diff, namespace, err)
		}
	}
	return diff, nil

}

func GetUnusedIngresses(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	resources := make(map[string]map[string][]ResourceInfo)
	for _, namespace := range filterOpts.Namespaces(clientset) {
		diff, err := processNamespaceIngresses(clientset, namespace, filterOpts, opts)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to process namespace %s: %v\n", namespace, err)
			continue
		}
		switch opts.GroupBy {
		case "namespace":
			resources[namespace] = make(map[string][]ResourceInfo)
			resources[namespace]["Ingress"] = diff
		case "resource":
			appendResources(resources, "Ingress", namespace, diff)
		}
	}

	var outputBuffer bytes.Buffer
	var jsonResponse []byte
	switch outputFormat {
	case "table":
		outputBuffer = FormatOutput(resources, opts)
	case "json", "yaml":
		var err error
		if jsonResponse, err = json.MarshalIndent(resources, "", "  "); err != nil {
			return "", err
		}
	}

	unusedIngresses, err := unusedResourceFormatter(outputFormat, outputBuffer, opts, jsonResponse)
	if err != nil {
		fmt.Printf("err: %v\n", err)
	}

	return unusedIngresses, nil
}
