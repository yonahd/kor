package kor

import (
	"context"
	"fmt"
	"os"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
)

func retrieveUsedPvcs(ctx context.Context, clientset kubernetes.Interface, namespace string) ([]string, error) {
	pods, err := clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		fmt.Printf("Failed to list Pods: %v\n", err)
		os.Exit(1)
	}
	var usedPvcs []string
	// Iterate through each Pod and check for PVC usage
	for _, pod := range pods.Items {
		for _, volume := range pod.Spec.Volumes {
			if volume.PersistentVolumeClaim != nil {
				usedPvcs = append(usedPvcs, volume.PersistentVolumeClaim.ClaimName)
			}
			// Include ephemeral PVC
			if volume.Ephemeral != nil && volume.Ephemeral.VolumeClaimTemplate != nil {
				// https://kubernetes.io/docs/concepts/storage/ephemeral-volumes/#persistentvolumeclaim-naming
				usedPvcs = append(usedPvcs, pod.GetObjectMeta().GetName()+"-"+volume.Name)
			}
		}
	}
	return usedPvcs, err
}

func processNamespacePvcs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]ResourceInfo, error) {
	pvcs, err := clientset.CoreV1().PersistentVolumeClaims(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	pvcNames, unusedPvcNames, err := splitCandidates(pvcs.Items, commonChecks{filterOpts: filterOpts})
	if err != nil {
		return nil, err
	}

	usedPvcs, err := retrieveUsedPvcs(filterOpts.RequestContext(), clientset, namespace)
	if err != nil {
		return nil, err
	}

	diff := unreferenced(usedPvcs, pvcNames, "PVC is not in use")
	diff = append(diff, unusedPvcNames...)

	return deleteUnused("Pvc", diff, clientset, namespace, filterOpts, opts), nil
}

func GetUnusedPvcs(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return getUnusedNamespaced("Pvc", processNamespacePvcs, filterOpts, clientset, outputFormat, opts)
}
