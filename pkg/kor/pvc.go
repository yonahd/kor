package kor

import (
	"context"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kinds"
)

func retrieveUsedPVCs(ctx context.Context, clientset kubernetes.Interface, namespace string) ([]string, error) {
	pods, err := listPodsAndCronJobPods(ctx, clientset, namespace)
	if err != nil {
		return nil, err
	}
	var usedPVCs []string
	// Iterate through each Pod and check for PVC usage
	for _, pod := range pods {
		for _, volume := range pod.Spec.Volumes {
			if volume.PersistentVolumeClaim != nil {
				usedPVCs = append(usedPVCs, volume.PersistentVolumeClaim.ClaimName)
			}
			// Include ephemeral PVC
			if volume.Ephemeral != nil && volume.Ephemeral.VolumeClaimTemplate != nil {
				// https://kubernetes.io/docs/concepts/storage/ephemeral-volumes/#persistentvolumeclaim-naming
				usedPVCs = append(usedPVCs, pod.GetObjectMeta().GetName()+"-"+volume.Name)
			}
		}
	}
	return usedPVCs, nil
}

func processNamespacePVCs(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]ResourceInfo, error) {
	pvcs, err := clientset.CoreV1().PersistentVolumeClaims(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	pvcNames, unusedPVCNames, err := splitCandidates(pvcs.Items, commonChecks{filterOpts: filterOpts})
	if err != nil {
		return nil, err
	}

	usedPVCs, err := retrieveUsedPVCs(filterOpts.RequestContext(), clientset, namespace)
	if err != nil {
		return nil, err
	}

	diff := unreferenced(usedPVCs, pvcNames, "PVC is not in use")
	diff = append(diff, unusedPVCNames...)

	return deleteUnused(kinds.PersistentVolumeClaim, diff, clientset, namespace, filterOpts, opts), nil
}

func GetUnusedPVCs(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return getUnusedNamespaced(kinds.PersistentVolumeClaim, processNamespacePVCs, filterOpts, clientset, outputFormat, opts)
}
