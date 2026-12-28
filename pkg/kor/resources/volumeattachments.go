package resources

import (
	"fmt"
	"os"

	storagev1 "k8s.io/api/storage/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
)

func processVolumeAttachments(clientset kubernetes.Interface, filterOpts *filters.Options) ([]core.ResourceInfo, error) {
	vaList, err := clientset.StorageV1().VolumeAttachments().List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	return core.FindUnused(vaList.Items, core.CommonChecks{FilterOpts: filterOpts}, func(va *storagev1.VolumeAttachment) (string, bool, error) {
		pvName := va.Spec.Source.PersistentVolumeName
		if pvName == nil || *pvName == "" {
			return "No PersistentVolume specified in VolumeAttachment", true, nil
		}
		if _, err := clientset.CoreV1().PersistentVolumes().Get(filterOpts.RequestContext(), *pvName, metav1.GetOptions{}); err != nil {
			if core.IsMissing(err) {
				return fmt.Sprintf("PersistentVolume %s does not exist", *pvName), true, nil
			}
			fmt.Fprintf(os.Stderr, "Warning: failed to get PersistentVolume %s, assuming it exists: %v\n", *pvName, err)
		}

		nodeName := va.Spec.NodeName
		if nodeName == "" {
			return "No node specified in VolumeAttachment", true, nil
		}
		if _, err := clientset.CoreV1().Nodes().Get(filterOpts.RequestContext(), nodeName, metav1.GetOptions{}); err != nil {
			if core.IsMissing(err) {
				return fmt.Sprintf("Node %s does not exist", nodeName), true, nil
			}
			fmt.Fprintf(os.Stderr, "Warning: failed to get Node %s, assuming it exists: %v\n", nodeName, err)
		}

		attacher := va.Spec.Attacher
		if attacher == "" {
			return "No attacher specified in VolumeAttachment", true, nil
		}
		if _, err := clientset.StorageV1().CSIDrivers().Get(filterOpts.RequestContext(), attacher, metav1.GetOptions{}); err != nil {
			if core.IsMissing(err) {
				return fmt.Sprintf("CSIDriver %s does not exist", attacher), true, nil
			}
			fmt.Fprintf(os.Stderr, "Warning: failed to get CSIDriver %s, assuming it exists: %v\n", attacher, err)
		}

		return "", false, nil
	})
}

func GetUnusedVolumeAttachments(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return core.GetUnusedClusterScoped("VolumeAttachment", processVolumeAttachments, filterOpts, clientset, outputFormat, opts)
}
