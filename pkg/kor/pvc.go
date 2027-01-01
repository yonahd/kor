package kor

import (
	"context"
	"fmt"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kinds"
)

func retrieveUsedPVCs(ctx context.Context, clientset kubernetes.Interface, namespace string) ([]string, error) {
	pods, err := listPodsAndTemplatePods(ctx, clientset, namespace)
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

// retrieveStatefulSetPVCs returns the names from pvcNames that match the
// <claimTemplate>-<statefulSet>-<ordinal> naming of a StatefulSet's volumeClaimTemplates in
// namespace. A scaled-down StatefulSet reuses these PVCs when it is scaled up again. Without
// access to StatefulSets no PVC is matched.
func retrieveStatefulSetPVCs(ctx context.Context, clientset kubernetes.Interface, namespace string, pvcNames []string) ([]string, error) {
	statefulSets, err := clientset.AppsV1().StatefulSets(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		if apierrors.IsForbidden(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to list %s: %w", kinds.StatefulSet.Plural(), err)
	}

	var prefixes []string
	for _, statefulSet := range statefulSets.Items {
		for _, claim := range statefulSet.Spec.VolumeClaimTemplates {
			if claim.Name != "" {
				prefixes = append(prefixes, claim.Name+"-"+statefulSet.Name+"-")
			}
		}
	}
	if len(prefixes) == 0 {
		return nil, nil
	}

	var usedPVCs []string
	for _, pvcName := range pvcNames {
		for _, prefix := range prefixes {
			if ordinal, ok := strings.CutPrefix(pvcName, prefix); ok && isStatefulSetOrdinal(ordinal) {
				usedPVCs = append(usedPVCs, pvcName)
				break
			}
		}
	}
	return usedPVCs, nil
}

// isStatefulSetOrdinal reports whether s is a plain non-negative decimal integer without leading
// zeros or sign.
func isStatefulSetOrdinal(s string) bool {
	if s == "" || (len(s) > 1 && s[0] == '0') {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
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

	statefulSetPVCs, err := retrieveStatefulSetPVCs(filterOpts.RequestContext(), clientset, namespace, pvcNames)
	if err != nil {
		return nil, err
	}
	usedPVCs = append(usedPVCs, statefulSetPVCs...)

	diff := unreferenced(usedPVCs, pvcNames, "PVC is not in use")
	diff = append(diff, unusedPVCNames...)

	return deleteUnused(kinds.PersistentVolumeClaim, diff, clientset, namespace, filterOpts, opts), nil
}

func GetUnusedPVCs(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return getUnusedNamespaced(kinds.PersistentVolumeClaim, processNamespacePVCs, filterOpts, clientset, outputFormat, opts)
}
