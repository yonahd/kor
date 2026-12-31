package kor

import (
	_ "embed"

	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kinds"
)

//go:embed exceptions/deployments/deployments.json
var deploymentsConfig []byte

func processNamespaceDeployments(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]ResourceInfo, error) {
	deploymentsList, err := clientset.AppsV1().Deployments(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	config, err := unmarshalConfig(deploymentsConfig)
	if err != nil {
		return nil, err
	}

	unused, err := findUnused(deploymentsList.Items, commonChecks{filterOpts: filterOpts, exceptions: config.ExceptionDeployments}, func(deployment *appsv1.Deployment) (string, bool, error) {
		return "Deployment has no replicas", *deployment.Spec.Replicas == 0, nil
	})
	if err != nil {
		return nil, err
	}

	return deleteUnused(kinds.Deployment, unused, clientset, namespace, filterOpts, opts), nil
}

func GetUnusedDeployments(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return getUnusedNamespaced(kinds.Deployment, processNamespaceDeployments, filterOpts, clientset, outputFormat, opts)
}
