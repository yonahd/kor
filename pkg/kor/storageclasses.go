package kor

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"slices"

	storagev1 "k8s.io/api/storage/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kinds"
)

//go:embed exceptions/storageclasses/storageclasses.json
var storageClassesConfig []byte

func retrieveUsedStorageClasses(ctx context.Context, clientset kubernetes.Interface) ([]string, error) {
	pvs, err := clientset.CoreV1().PersistentVolumes().List(ctx, metav1.ListOptions{})
	if err != nil {
		fmt.Printf("Failed to list PVs: %v\n", err)
		os.Exit(1)
	}

	pvcs, err := clientset.CoreV1().PersistentVolumeClaims("").List(ctx, metav1.ListOptions{})
	if err != nil {
		fmt.Printf("Failed to list PVCs: %v\n", err)
		os.Exit(1)
	}

	var usedStorageClasses []string
	addClaimStorageClass := func(name *string) {
		if name != nil {
			usedStorageClasses = append(usedStorageClasses, *name)
		}
	}

	// Iterate through each PV and check for StorageClass usage
	for _, pv := range pvs.Items {
		if pv.Spec.StorageClassName != "" {
			usedStorageClasses = append(usedStorageClasses, pv.Spec.StorageClassName)
		}
	}

	// Iterate through each PVC and check for StorageClass usage
	for _, pvc := range pvcs.Items {
		addClaimStorageClass(pvc.Spec.StorageClassName)
	}

	if statefulSets, err := clientset.AppsV1().StatefulSets(metav1.NamespaceAll).List(ctx, metav1.ListOptions{}); err == nil {
		for _, statefulSet := range statefulSets.Items {
			for _, claim := range statefulSet.Spec.VolumeClaimTemplates {
				addClaimStorageClass(claim.Spec.StorageClassName)
			}
		}
	} else if !apierrors.IsForbidden(err) {
		return nil, fmt.Errorf("failed to list %s: %w", kinds.StatefulSet.Plural(), err)
	}

	// Pods are left out, because the PVCs of their ephemeral volumes are checked above.
	templatePods, err := listTemplatePods(ctx, clientset, metav1.NamespaceAll)
	if err != nil {
		return nil, err
	}
	for _, pod := range templatePods {
		for _, volume := range pod.Spec.Volumes {
			if volume.Ephemeral != nil && volume.Ephemeral.VolumeClaimTemplate != nil {
				addClaimStorageClass(volume.Ephemeral.VolumeClaimTemplate.Spec.StorageClassName)
			}
		}
	}

	return usedStorageClasses, nil
}

func isDefaultStorageClass(sc storagev1.StorageClass) bool {
	return sc.Annotations["storageclass.kubernetes.io/is-default-class"] == "true" ||
		sc.Annotations["storageclass.beta.kubernetes.io/is-default-class"] == "true"
}

func processStorageClasses(clientset kubernetes.Interface, filterOpts *filters.Options) ([]ResourceInfo, error) {
	scs, err := clientset.StorageV1().StorageClasses().List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	config, err := unmarshalConfig(storageClassesConfig)
	if err != nil {
		return nil, err
	}

	// Skip default StorageClasses as they are used by PVCs without an explicit StorageClass
	items := slices.DeleteFunc(scs.Items, isDefaultStorageClass)

	storageClassNames, unusedStorageClasses, err := splitCandidates(items, commonChecks{filterOpts: filterOpts, exceptions: config.ExceptionStorageClasses})
	if err != nil {
		return nil, err
	}

	usedStorageClasses, err := retrieveUsedStorageClasses(filterOpts.RequestContext(), clientset)
	if err != nil {
		return nil, err
	}

	return append(unusedStorageClasses, unreferenced(usedStorageClasses, storageClassNames, "Not in Use")...), nil
}

func GetUnusedStorageClasses(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return getUnusedClusterScoped(kinds.StorageClass, processStorageClasses, filterOpts, clientset, outputFormat, opts)
}
