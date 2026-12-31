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

//go:embed exceptions/statefulsets/statefulsets.json
var statefulSetConfig []byte

func processNamespaceStatefulSets(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]ResourceInfo, error) {
	statefulSetsList, err := clientset.AppsV1().StatefulSets(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	config, err := unmarshalConfig(statefulSetConfig)
	if err != nil {
		return nil, err
	}

	unused, err := findUnused(statefulSetsList.Items, commonChecks{filterOpts: filterOpts, exceptions: config.ExceptionStatefulSets, exceptionsFirst: true}, func(statefulSet *appsv1.StatefulSet) (string, bool, error) {
		return "StatefulSet has no replicas", *statefulSet.Spec.Replicas == 0, nil
	})
	if err != nil {
		return nil, err
	}

	return deleteUnused(kinds.StatefulSet, unused, clientset, namespace, filterOpts, opts), nil
}

func GetUnusedStatefulSets(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return getUnusedNamespacedOmitEmpty(kinds.StatefulSet, processNamespaceStatefulSets, filterOpts, clientset, outputFormat, opts)
}
