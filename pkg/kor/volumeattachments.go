package kor

import (
	"context"
	"fmt"
	"os"
	"slices"

	storagev1 "k8s.io/api/storage/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kinds"
)

// isDriverOnNode checks if the CSI driver is registered on the Node. The CSIDriver object is
// optional, so a driver without one can still have volumes attached.
func isDriverOnNode(ctx context.Context, clientset kubernetes.Interface, driver, nodeName string) bool {
	csiNode, err := clientset.StorageV1().CSINodes().Get(ctx, nodeName, metav1.GetOptions{})
	if err != nil {
		if isMissing(err) {
			return false
		}
		fmt.Fprintf(os.Stderr, "Warning: failed to get CSINode %s, assuming it has the driver %s: %v\n", nodeName, driver, err)
		return true
	}
	return slices.ContainsFunc(csiNode.Spec.Drivers, func(d storagev1.CSINodeDriver) bool { return d.Name == driver })
}

func processVolumeAttachments(clientset kubernetes.Interface, filterOpts *filters.Options) ([]ResourceInfo, error) {
	vaList, err := clientset.StorageV1().VolumeAttachments().List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	return findUnused(vaList.Items, commonChecks{filterOpts: filterOpts}, func(va *storagev1.VolumeAttachment) (string, bool, error) {
		// A volume that is defined in the Pod itself has an inline spec instead of a PersistentVolume
		if va.Spec.Source.InlineVolumeSpec == nil {
			pvName := va.Spec.Source.PersistentVolumeName
			if pvName == nil || *pvName == "" {
				return "No PersistentVolume specified in VolumeAttachment", true, nil
			}
			if _, err := clientset.CoreV1().PersistentVolumes().Get(filterOpts.RequestContext(), *pvName, metav1.GetOptions{}); err != nil {
				if isMissing(err) {
					return fmt.Sprintf("PersistentVolume %s does not exist", *pvName), true, nil
				}
				fmt.Fprintf(os.Stderr, "Warning: failed to get PersistentVolume %s, assuming it exists: %v\n", *pvName, err)
			}
		}

		nodeName := va.Spec.NodeName
		if nodeName == "" {
			return "No Node specified in VolumeAttachment", true, nil
		}
		if _, err := clientset.CoreV1().Nodes().Get(filterOpts.RequestContext(), nodeName, metav1.GetOptions{}); err != nil {
			if isMissing(err) {
				return fmt.Sprintf("Node %s does not exist", nodeName), true, nil
			}
			fmt.Fprintf(os.Stderr, "Warning: failed to get Node %s, assuming it exists: %v\n", nodeName, err)
		}

		attacher := va.Spec.Attacher
		if attacher == "" {
			return "No attacher specified in VolumeAttachment", true, nil
		}
		if _, err := clientset.StorageV1().CSIDrivers().Get(filterOpts.RequestContext(), attacher, metav1.GetOptions{}); err != nil {
			if isMissing(err) {
				return fmt.Sprintf("CSIDriver %s does not exist", attacher), !isDriverOnNode(filterOpts.RequestContext(), clientset, attacher, nodeName), nil
			}
			fmt.Fprintf(os.Stderr, "Warning: failed to get CSIDriver %s, assuming it exists: %v\n", attacher, err)
		}

		return "", false, nil
	})
}

func GetUnusedVolumeAttachments(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return getUnusedClusterScoped(kinds.VolumeAttachment, processVolumeAttachments, filterOpts, clientset, outputFormat, opts)
}
