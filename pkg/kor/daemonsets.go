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

//go:embed exceptions/daemonsets/daemonsets.json
var daemonSetsConfig []byte

func processNamespaceDaemonSets(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]ResourceInfo, error) {
	daemonSetsList, err := clientset.AppsV1().DaemonSets(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	config, err := unmarshalConfig(daemonSetsConfig)
	if err != nil {
		return nil, err
	}

	unused, err := findUnused(daemonSetsList.Items, commonChecks{filterOpts: filterOpts, exceptions: config.ExceptionDaemonSets, exceptionsFirst: true}, func(daemonSet *appsv1.DaemonSet) (string, bool, error) {
		return "DaemonSet has no replicas", daemonSet.Status.CurrentNumberScheduled == 0, nil
	})
	if err != nil {
		return nil, err
	}

	return deleteUnused(kinds.DaemonSet, unused, clientset, namespace, filterOpts, opts), nil
}

func GetUnusedDaemonSets(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return getUnusedNamespaced(kinds.DaemonSet, processNamespaceDaemonSets, filterOpts, clientset, outputFormat, opts)
}
