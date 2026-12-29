package resources

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
)

func processPvs(clientset kubernetes.Interface, filterOpts *filters.Options) ([]core.ResourceInfo, error) {
	pvs, err := clientset.CoreV1().PersistentVolumes().List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, err
	}

	return core.FindUnused(pvs.Items, core.CommonChecks{FilterOpts: filterOpts}, func(pv *corev1.PersistentVolume) (string, bool, error) {
		return "Persistent Volume is not in use", pv.Status.Phase != corev1.VolumeBound, nil
	})
}

func GetUnusedPvs(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return core.GetUnusedClusterScoped("Pv", processPvs, filterOpts, clientset, outputFormat, opts)
}
