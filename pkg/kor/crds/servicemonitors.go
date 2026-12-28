package crds

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"sync"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
)

//go:embed exceptions/servicemonitors/servicemonitors.json
var serviceMonitorsConfig []byte

const serviceMonitorType = "ServiceMonitor"

var serviceMonitorGVR = schema.GroupVersionResource{
	Group:    "monitoring.coreos.com",
	Version:  "v1",
	Resource: "servicemonitors",
}

// serviceMonitor holds the ServiceMonitor fields needed to find its targets. It
// avoids a dependency on the Prometheus Operator module.
type serviceMonitor struct {
	Spec struct {
		Selector          metav1.LabelSelector `json:"selector"`
		NamespaceSelector struct {
			Any        bool     `json:"any"`
			MatchNames []string `json:"matchNames"`
		} `json:"namespaceSelector"`
		Endpoints []struct {
			Port string `json:"port"`
		} `json:"endpoints"`
	} `json:"spec"`
}

// serviceLister lists the Services of each namespace at most once, because many
// ServiceMonitors usually select from the same namespaces.
type serviceLister struct {
	ctx         context.Context
	clientset   kubernetes.Interface
	mu          sync.Mutex
	byNamespace map[string]func() ([]corev1.Service, error)
}

func newServiceLister(ctx context.Context, clientset kubernetes.Interface) *serviceLister {
	return &serviceLister{ctx: ctx, clientset: clientset, byNamespace: make(map[string]func() ([]corev1.Service, error))}
}

func (l *serviceLister) list(namespace string) ([]corev1.Service, error) {
	l.mu.Lock()
	list, ok := l.byNamespace[namespace]
	if !ok {
		list = sync.OnceValues(func() ([]corev1.Service, error) {
			services, err := l.clientset.CoreV1().Services(namespace).List(l.ctx, metav1.ListOptions{})
			if err != nil {
				return nil, err
			}
			return services.Items, nil
		})
		l.byNamespace[namespace] = list
	}
	l.mu.Unlock()
	return list()
}

// targetNamespaces returns the namespaces the ServiceMonitor selects Services from.
func (m *serviceMonitor) targetNamespaces(ownNamespace string) []string {
	if m.Spec.NamespaceSelector.Any {
		return []string{metav1.NamespaceAll}
	}
	if len(m.Spec.NamespaceSelector.MatchNames) > 0 {
		return m.Spec.NamespaceSelector.MatchNames
	}
	return []string{ownNamespace}
}

// scrapes reports whether any endpoint of the ServiceMonitor can match the Service.
// Endpoints without a port name (targetPort or neither) depend on the pods behind
// the Service, so they are assumed to match.
func (m *serviceMonitor) scrapes(service *corev1.Service) bool {
	for _, endpoint := range m.Spec.Endpoints {
		if endpoint.Port == "" {
			return true
		}
		for _, port := range service.Spec.Ports {
			if port.Name == endpoint.Port {
				return true
			}
		}
	}
	return false
}

// unusedServiceMonitorReason returns why the ServiceMonitor has nothing to scrape,
// or an empty string if it is in use.
func unusedServiceMonitorReason(monitor *serviceMonitor, services *serviceLister, namespace string) (string, error) {
	selector, err := metav1.LabelSelectorAsSelector(&monitor.Spec.Selector)
	if err != nil {
		return "", fmt.Errorf("invalid selector: %w", err)
	}

	selectsService := false
	var listErr error
	for _, targetNamespace := range monitor.targetNamespaces(namespace) {
		candidates, err := services.list(targetNamespace)
		if err != nil {
			// A Service in another target namespace can still prove it is used
			listErr = err
			continue
		}
		for i := range candidates {
			if !selector.Matches(labels.Set(candidates[i].Labels)) {
				continue
			}
			selectsService = true
			if monitor.scrapes(&candidates[i]) {
				return "", nil
			}
		}
	}
	if listErr != nil {
		return "", fmt.Errorf("failed to list target services: %w", listErr)
	}

	if selectsService {
		return "ServiceMonitor endpoints do not match any port of the selected Services", nil
	}
	return "ServiceMonitor does not select any Service", nil
}

func processNamespaceServiceMonitors(dynamicClient dynamic.Interface, services *serviceLister, namespace string, filterOpts *filters.Options, opts common.Opts) ([]core.ResourceInfo, error) {
	monitors, err := dynamicClient.Resource(serviceMonitorGVR).Namespace(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		// The Prometheus Operator CRDs are not installed in this cluster
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}

	config, err := core.UnmarshalConfig(serviceMonitorsConfig)
	if err != nil {
		return nil, err
	}

	checks := core.CommonChecks{FilterOpts: filterOpts, Exceptions: config.ExceptionServiceMonitors}
	unused, err := core.FindUnused(monitors.Items, checks, func(object *unstructured.Unstructured) (string, bool, error) {
		// When it is unclear what a ServiceMonitor selects, it is treated as used
		var monitor serviceMonitor
		if err := runtime.DefaultUnstructuredConverter.FromUnstructured(object.Object, &monitor); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to read ServiceMonitor %s in namespace %s: %v\n", object.GetName(), namespace, err)
			return "", false, nil
		}
		reason, err := unusedServiceMonitorReason(&monitor, services, namespace)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to check ServiceMonitor %s in namespace %s: %v\n", object.GetName(), namespace, err)
			return "", false, nil
		}
		return reason, reason != "", nil
	})
	if err != nil {
		return nil, err
	}

	if opts.DeleteFlag {
		if unused, err = DeleteResource(filterOpts.RequestContext(), unused, dynamicClient, namespace, serviceMonitorType, opts.NoInteractive); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to delete ServiceMonitor %s in namespace %s: %v\n", unused, namespace, err)
		}
	}
	return unused, nil
}

func GetUnusedServiceMonitors(filterOpts *filters.Options, clientset kubernetes.Interface, dynamicClient dynamic.Interface, outputFormat string, opts common.Opts) (string, error) {
	services := newServiceLister(filterOpts.RequestContext(), clientset)
	scan := func(_ kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]core.ResourceInfo, error) {
		return processNamespaceServiceMonitors(dynamicClient, services, namespace, filterOpts, opts)
	}
	return core.GetUnusedNamespaced(serviceMonitorType, scan, filterOpts, clientset, outputFormat, opts)
}
