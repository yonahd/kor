package resources

import (
	"context"
	"fmt"
	"os"

	v1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
)

func validateServiceBackend(ctx context.Context, clientset kubernetes.Interface, namespace string, backend *v1.IngressBackend) bool {
	if backend.Service != nil {
		serviceName := backend.Service.Name

		if _, err := clientset.CoreV1().Services(namespace).Get(ctx, serviceName, metav1.GetOptions{}); err != nil {
			if core.IsMissing(err) {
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
		if pass, _ := core.Filter.SetObject(&ingress).Run(filterOpts); pass {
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

func retrieveIngressNames(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options) ([]string, []core.ResourceInfo, error) {
	ingresses, err := clientset.NetworkingV1().Ingresses(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, nil, err
	}

	return core.SplitCandidates(ingresses.Items, core.CommonChecks{FilterOpts: filterOpts})
}

func processNamespaceIngresses(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]core.ResourceInfo, error) {
	usedIngresses, err := retrieveUsedIngress(clientset, namespace, filterOpts)
	if err != nil {
		return nil, err
	}
	ingressNames, unusedIngressNames, err := retrieveIngressNames(clientset, namespace, filterOpts)
	if err != nil {
		return nil, err
	}

	diff := core.Unreferenced(usedIngresses, ingressNames, "Ingress does not have a valid backend service")
	diff = append(diff, unusedIngressNames...)

	return core.DeleteUnused("Ingress", diff, clientset, namespace, filterOpts, opts), nil
}

func GetUnusedIngresses(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return core.GetUnusedNamespaced("Ingress", processNamespaceIngresses, filterOpts, clientset, outputFormat, opts)
}
