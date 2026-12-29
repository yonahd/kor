package resources

import (
	"context"
	_ "embed"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
)

//go:embed exceptions/configmaps/configmaps.json
var configMapsConfig []byte

func retrieveUsedCM(ctx context.Context, clientset kubernetes.Interface, namespace string) ([]string, []string, []string, []string, error) {
	var volumesCM []string
	var envCM []string
	var envFromCM []string
	var envFromInitContainerCM []string

	pods, err := clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, nil, nil, nil, err
	}

	for _, pod := range pods.Items {
		for _, volume := range pod.Spec.Volumes {
			if volume.ConfigMap != nil {
				volumesCM = append(volumesCM, volume.ConfigMap.Name)
			}
			if volume.Projected != nil {
				for _, source := range volume.Projected.Sources {
					if source.ConfigMap != nil {
						volumesCM = append(volumesCM, source.ConfigMap.Name)
					}
				}
			}
		}
		for _, container := range pod.Spec.Containers {
			for _, env := range container.Env {
				if env.ValueFrom != nil && env.ValueFrom.ConfigMapKeyRef != nil {
					envCM = append(envCM, env.ValueFrom.ConfigMapKeyRef.Name)
				}
			}
			for _, envFrom := range container.EnvFrom {
				if envFrom.ConfigMapRef != nil {
					envFromCM = append(envFromCM, envFrom.ConfigMapRef.Name)
				}
			}
		}
		for _, initContainer := range pod.Spec.InitContainers {
			for _, env := range initContainer.Env {
				if env.ValueFrom != nil && env.ValueFrom.ConfigMapKeyRef != nil {
					envFromInitContainerCM = append(envFromInitContainerCM, env.ValueFrom.ConfigMapKeyRef.Name)
				}
			}
			for _, envFrom := range initContainer.EnvFrom {
				if envFrom.ConfigMapRef != nil {
					envFromInitContainerCM = append(envFromInitContainerCM, envFrom.ConfigMapRef.Name)
				}
			}
		}
		for _, container := range pod.Spec.EphemeralContainers {
			for _, env := range container.Env {
				if env.ValueFrom != nil && env.ValueFrom.ConfigMapKeyRef != nil {
					envCM = append(envCM, env.ValueFrom.ConfigMapKeyRef.Name)
				}
			}
			for _, envFrom := range container.EnvFrom {
				if envFrom.ConfigMapRef != nil {
					envFromCM = append(envFromCM, envFrom.ConfigMapRef.Name)
				}
			}
		}
	}

	return volumesCM, envCM, envFromCM, envFromInitContainerCM, nil
}

func retrieveConfigMapNames(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options) ([]string, []core.ResourceInfo, error) {
	configmaps, err := clientset.CoreV1().ConfigMaps(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, nil, err
	}

	config, err := core.UnmarshalConfig(configMapsConfig)
	if err != nil {
		return nil, nil, err
	}

	return core.SplitCandidates(configmaps.Items, core.CommonChecks{FilterOpts: filterOpts, Exceptions: config.ExceptionConfigMaps})
}

func processNamespaceCM(clientset kubernetes.Interface, monitorRefs *serviceMonitorReferences, namespace string, filterOpts *filters.Options, opts common.Opts) ([]core.ResourceInfo, error) {
	volumesCM, envCM, envFromCM, envFromInitContainerCM, err := retrieveUsedCM(filterOpts.RequestContext(), clientset, namespace)
	if err != nil {
		return nil, err
	}

	volumesCM = core.RemoveDuplicatesAndSort(volumesCM)
	envCM = core.RemoveDuplicatesAndSort(envCM)
	envFromCM = core.RemoveDuplicatesAndSort(envFromCM)
	envFromInitContainerCM = core.RemoveDuplicatesAndSort(envFromInitContainerCM)

	refs, err := monitorRefs.get(namespace)
	if err != nil {
		return nil, err
	}

	configMapNames, unusedConfigmapNames, err := retrieveConfigMapNames(clientset, namespace, filterOpts)
	if err != nil {
		return nil, err
	}

	var usedConfigMaps []string
	slicesToAppend := [][]string{
		volumesCM,
		envCM,
		envFromCM,
		envFromInitContainerCM,
		refs.configMaps,
	}

	for _, slice := range slicesToAppend {
		usedConfigMaps = append(usedConfigMaps, slice...)
	}

	diff := core.Unreferenced(usedConfigMaps, configMapNames, "ConfigMap is not used in any pod or container")
	diff = append(diff, unusedConfigmapNames...)

	return core.DeleteUnused("ConfigMap", diff, clientset, namespace, filterOpts, opts), nil
}

func GetUnusedConfigmaps(filterOpts *filters.Options, clientset kubernetes.Interface, dynamicClient dynamic.Interface, outputFormat string, opts common.Opts) (string, error) {
	monitorRefs := newServiceMonitorReferences(filterOpts.RequestContext(), dynamicClient)
	scan := func(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]core.ResourceInfo, error) {
		return processNamespaceCM(clientset, monitorRefs, namespace, filterOpts, opts)
	}
	return core.GetUnusedNamespaced("ConfigMap", scan, filterOpts, clientset, outputFormat, opts)
}
