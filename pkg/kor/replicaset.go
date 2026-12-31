package kor

import (
	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kinds"
)

func processNamespaceReplicaSets(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]ResourceInfo, error) {
	replicaSetList, err := clientset.AppsV1().ReplicaSets(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	unused, err := findUnused(replicaSetList.Items, commonChecks{filterOpts: filterOpts}, func(replicaSet *appsv1.ReplicaSet) (string, bool, error) {
		// if the ReplicaSet is specified 0 replica and current available & ready & fullyLabeled replica count is all 0, think the ReplicaSet is completed
		completed := *replicaSet.Spec.Replicas == 0 && replicaSet.Status.AvailableReplicas == 0 && replicaSet.Status.ReadyReplicas == 0 && replicaSet.Status.FullyLabeledReplicas == 0
		return "ReplicaSet is not in use", completed, nil
	})
	if err != nil {
		return nil, err
	}

	return deleteUnused(kinds.ReplicaSet, unused, clientset, namespace, filterOpts, opts), nil
}

func GetUnusedReplicaSets(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return getUnusedNamespaced(kinds.ReplicaSet, processNamespaceReplicaSets, filterOpts, clientset, outputFormat, opts)
}
