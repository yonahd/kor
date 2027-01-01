package kor

import (
	"context"
	_ "embed"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kinds"
)

//go:embed exceptions/configmaps/configmaps.json
var configMapsConfig []byte

func retrieveUsedConfigMaps(ctx context.Context, clientset kubernetes.Interface, namespace string) ([]string, []string, []string, []string, error) {
	var volumeConfigMaps []string
	var envConfigMaps []string
	var envFromConfigMaps []string
	var envFromInitContainerConfigMaps []string

	pods, err := listPodsAndTemplatePods(ctx, clientset, namespace)
	if err != nil {
		return nil, nil, nil, nil, err
	}

	for _, pod := range pods {
		for _, volume := range pod.Spec.Volumes {
			if volume.ConfigMap != nil {
				volumeConfigMaps = append(volumeConfigMaps, volume.ConfigMap.Name)
			}
			if volume.Projected != nil {
				for _, source := range volume.Projected.Sources {
					if source.ConfigMap != nil {
						volumeConfigMaps = append(volumeConfigMaps, source.ConfigMap.Name)
					}
				}
			}
		}
		for _, container := range pod.Spec.Containers {
			for _, env := range container.Env {
				if env.ValueFrom != nil && env.ValueFrom.ConfigMapKeyRef != nil {
					envConfigMaps = append(envConfigMaps, env.ValueFrom.ConfigMapKeyRef.Name)
				}
			}
			for _, envFrom := range container.EnvFrom {
				if envFrom.ConfigMapRef != nil {
					envFromConfigMaps = append(envFromConfigMaps, envFrom.ConfigMapRef.Name)
				}
			}
		}
		for _, initContainer := range pod.Spec.InitContainers {
			for _, env := range initContainer.Env {
				if env.ValueFrom != nil && env.ValueFrom.ConfigMapKeyRef != nil {
					envFromInitContainerConfigMaps = append(envFromInitContainerConfigMaps, env.ValueFrom.ConfigMapKeyRef.Name)
				}
			}
			for _, envFrom := range initContainer.EnvFrom {
				if envFrom.ConfigMapRef != nil {
					envFromInitContainerConfigMaps = append(envFromInitContainerConfigMaps, envFrom.ConfigMapRef.Name)
				}
			}
		}
		for _, container := range pod.Spec.EphemeralContainers {
			for _, env := range container.Env {
				if env.ValueFrom != nil && env.ValueFrom.ConfigMapKeyRef != nil {
					envConfigMaps = append(envConfigMaps, env.ValueFrom.ConfigMapKeyRef.Name)
				}
			}
			for _, envFrom := range container.EnvFrom {
				if envFrom.ConfigMapRef != nil {
					envFromConfigMaps = append(envFromConfigMaps, envFrom.ConfigMapRef.Name)
				}
			}
		}
	}

	return volumeConfigMaps, envConfigMaps, envFromConfigMaps, envFromInitContainerConfigMaps, nil
}

func retrieveConfigMapNames(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options) ([]string, []ResourceInfo, error) {
	configMaps, err := clientset.CoreV1().ConfigMaps(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, nil, err
	}

	config, err := unmarshalConfig(configMapsConfig)
	if err != nil {
		return nil, nil, err
	}

	return splitCandidates(configMaps.Items, commonChecks{filterOpts: filterOpts, exceptions: config.ExceptionConfigMaps})
}

func processNamespaceConfigMaps(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]ResourceInfo, error) {
	volumeConfigMaps, envConfigMaps, envFromConfigMaps, envFromInitContainerConfigMaps, err := retrieveUsedConfigMaps(filterOpts.RequestContext(), clientset, namespace)
	if err != nil {
		return nil, err
	}

	volumeConfigMaps = RemoveDuplicatesAndSort(volumeConfigMaps)
	envConfigMaps = RemoveDuplicatesAndSort(envConfigMaps)
	envFromConfigMaps = RemoveDuplicatesAndSort(envFromConfigMaps)
	envFromInitContainerConfigMaps = RemoveDuplicatesAndSort(envFromInitContainerConfigMaps)

	configMapNames, unusedConfigMapNames, err := retrieveConfigMapNames(clientset, namespace, filterOpts)
	if err != nil {
		return nil, err
	}

	var usedConfigMaps []string
	slicesToAppend := [][]string{
		volumeConfigMaps,
		envConfigMaps,
		envFromConfigMaps,
		envFromInitContainerConfigMaps,
	}

	for _, slice := range slicesToAppend {
		usedConfigMaps = append(usedConfigMaps, slice...)
	}

	diff := unreferenced(usedConfigMaps, configMapNames, "ConfigMap is not used in any Pod or container")
	diff = append(diff, unusedConfigMapNames...)

	return deleteUnused(kinds.ConfigMap, diff, clientset, namespace, filterOpts, opts), nil
}

func GetUnusedConfigMaps(filterOpts *filters.Options, clientset kubernetes.Interface, outputFormat string, opts common.Opts) (string, error) {
	return getUnusedNamespaced(kinds.ConfigMap, processNamespaceConfigMaps, filterOpts, clientset, outputFormat, opts)
}
