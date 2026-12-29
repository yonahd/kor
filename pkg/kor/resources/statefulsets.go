package resources

import (
	_ "embed"

	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
)

//go:embed exceptions/statefulsets/statefulsets.json
var statefulsetConfig []byte

func processNamespaceStatefulSets(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]core.ResourceInfo, error) {
	statefulSetsList, err := clientset.AppsV1().StatefulSets(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	config, err := core.UnmarshalConfig(statefulsetConfig)
	if err != nil {
		return nil, err
	}

	unused, err := core.FindUnused(statefulSetsList.Items, core.CommonChecks{FilterOpts: filterOpts, Exceptions: config.ExceptionConfigMaps, ExceptionsFirst: true}, func(statefulSet *appsv1.StatefulSet) (string, bool, error) {
		return "StatefulSet has no replicas", *statefulSet.Spec.Replicas == 0, nil
	})
	if err != nil {
		return nil, err
	}

	return core.DeleteUnused("StatefulSet", unused, clientset, namespace, filterOpts, opts), nil
}

func GetUnusedStatefulSets(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return core.GetUnusedNamespacedOmitEmpty("StatefulSet", processNamespaceStatefulSets, filterOpts, clientset, outputFormat, opts)
}
