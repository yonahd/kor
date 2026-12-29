package kor

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"

	discoveryv1 "k8s.io/api/discovery/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

//go:embed exceptions/services/services.json
var servicesConfig []byte

func processNamespaceServices(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]ResourceInfo, error) {
	// Services stuck on finalizers carry their own finalizers and deletion timestamp, so they
	// are found by listing Services. EndpointSlices only tell us about the usage of a Service.
	services, err := clientset.CoreV1().Services(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	endpointSlices, err := clientset.DiscoveryV1().EndpointSlices(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	config, err := unmarshalConfig(servicesConfig)
	if err != nil {
		return nil, err
	}

	var endpointsWithoutSubsets []ResourceInfo
	// Services that need no further look: owned ones that are skipped, and those already reported
	done := make(map[string]struct{})

	for _, service := range services.Items {
		// Skip resources with ownerReferences if the general flag is set
		if filterOpts.IgnoreOwnerReferences && len(service.OwnerReferences) > 0 {
			done[service.Name] = struct{}{}
			continue
		}

		if pass, _ := filter.SetObject(&service).Run(filterOpts); pass {
			continue
		}

		exceptionFound, err := isResourceException(service.Name, service.Namespace, config.ExceptionServices)
		if err != nil {
			return nil, err
		}

		if exceptionFound {
			continue
		}

		if CheckFinalizers(service.Finalizers, service.DeletionTimestamp) {
			done[service.Name] = struct{}{}
			endpointsWithoutSubsets = append(endpointsWithoutSubsets, ResourceInfo{Name: service.Name, Reason: pendingDeletionReason})
		}
	}

	// A Service can have several EndpointSlices, e.g. one per IP family, and is in use if any of them has endpoints
	hasEndpoints := make(map[string]bool)

	for _, endpoints := range endpointSlices.Items {
		if len(endpoints.Endpoints) > 0 {
			hasEndpoints[endpoints.Labels[discoveryv1.LabelServiceName]] = true
		}
	}

	for _, endpoints := range endpointSlices.Items {
		if pass, _ := filter.SetObject(&endpoints).Run(filterOpts); pass {
			continue
		}

		// The label is optional: without it the EndpointSlice says nothing about any Service
		serviceName := endpoints.Labels[discoveryv1.LabelServiceName]
		if serviceName == "" {
			continue
		}

		exceptionFound, err := isResourceException(serviceName, endpoints.Namespace, config.ExceptionServices)
		if err != nil {
			return nil, err
		}

		if exceptionFound {
			continue
		}

		status := ResourceInfo{Name: serviceName}

		if _, found := done[status.Name]; found {
			continue
		}

		if endpoints.Labels["kor/used"] == "false" {
			status.Reason = "Marked with unused label"
		} else if !hasEndpoints[status.Name] {
			status.Reason = "Service has no endpointslices"
		} else {
			continue
		}

		done[status.Name] = struct{}{}
		endpointsWithoutSubsets = append(endpointsWithoutSubsets, status)
	}

	if opts.DeleteFlag {
		if endpointsWithoutSubsets, err = DeleteResource(filterOpts.RequestContext(), endpointsWithoutSubsets, clientset, namespace, "Service", opts.NoInteractive); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to delete Service %s in namespace %s: %v\n", endpointsWithoutSubsets, namespace, err)
		}
	}

	return endpointsWithoutSubsets, nil
}

func GetUnusedServices(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	resources := make(map[string]map[string][]ResourceInfo)

	for _, namespace := range filterOpts.Namespaces(clientset) {
		diff, err := processNamespaceServices(clientset, namespace, filterOpts, opts)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to process namespace %s: %v\n", namespace, err)
			continue
		}

		switch opts.GroupBy {
		case "namespace":
			if diff != nil {
				resources[namespace] = make(map[string][]ResourceInfo)
				resources[namespace]["Service"] = diff
			}
		case "resource":
			if diff != nil {
				appendResources(resources, "Service", namespace, diff)
			}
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

	unusedServices, err := unusedResourceFormatter(outputFormat, outputBuffer, opts, jsonResponse)
	if err != nil {
		fmt.Printf("err: %v\n", err)
	}

	return unusedServices, nil
}
