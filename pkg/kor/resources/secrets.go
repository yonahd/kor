package resources

import (
	"context"
	_ "embed"
	"fmt"
	"slices"
	"sync"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	_ "k8s.io/client-go/plugin/pkg/client/auth/oidc"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
)

var exceptionSecretTypes = []string{
	`helm.sh/release.v1`,
	`kubernetes.io/dockerconfigjson`,
	`kubernetes.io/dockercfg`,
	`kubernetes.io/service-account-token`,
}

//go:embed exceptions/secrets/secrets.json
var secretsConfig []byte

func retrieveIngressTLS(ctx context.Context, clientset kubernetes.Interface, namespace string) ([]string, error) {
	secretNames := make([]string, 0)
	ingressList, err := clientset.NetworkingV1().Ingresses(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve Ingress resources: %v", err)
	}

	// Extract secret names from Ingress TLS
	for _, ingress := range ingressList.Items {
		for _, tls := range ingress.Spec.TLS {
			secretNames = append(secretNames, tls.SecretName)
		}
	}

	return secretNames, nil

}

// retrievePersistentVolumeSecrets returns, by namespace, the Secrets that CSI
// PersistentVolumes reference for their mount, stage, publish or expand calls,
// as statically provisioned SMB, NFS or Azure Files volumes do. PersistentVolumes
// are cluster scoped, so they are listed once for all namespaces. Without access
// to PersistentVolumes no reference is returned.
func retrievePersistentVolumeSecrets(ctx context.Context, clientset kubernetes.Interface) (map[string][]string, error) {
	pvs, err := clientset.CoreV1().PersistentVolumes().List(ctx, metav1.ListOptions{})
	if err != nil {
		if apierrors.IsForbidden(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to retrieve PersistentVolumes: %v", err)
	}

	secretNames := make(map[string][]string)
	for _, pv := range pvs.Items {
		csi := pv.Spec.CSI
		if csi == nil {
			continue
		}
		for _, ref := range []*corev1.SecretReference{
			csi.ControllerPublishSecretRef,
			csi.NodeStageSecretRef,
			csi.NodePublishSecretRef,
			csi.ControllerExpandSecretRef,
			csi.NodeExpandSecretRef,
		} {
			if ref != nil && ref.Name != "" && ref.Namespace != "" {
				secretNames[ref.Namespace] = append(secretNames[ref.Namespace], ref.Name)
			}
		}
	}
	return secretNames, nil
}

// persistentVolumeSecretsOnce lists the PersistentVolume Secret references the
// first time it is called and returns the same result afterwards, so commands
// that go through several namespaces list PersistentVolumes only once.
func persistentVolumeSecretsOnce(ctx context.Context, clientset kubernetes.Interface) func() (map[string][]string, error) {
	return sync.OnceValues(func() (map[string][]string, error) {
		return retrievePersistentVolumeSecrets(ctx, clientset)
	})
}

func retrieveUsedSecret(ctx context.Context, clientset kubernetes.Interface, namespace string) ([]string, []string, []string, []string, []string, []string, error) {
	var envSecrets []string
	var envSecrets2 []string
	var volumeSecrets []string
	var pullSecrets []string
	var initContainerEnvSecrets []string

	// Retrieve pods in the specified namespace
	pods, err := clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, nil, nil, nil, nil, nil, err
	}

	// Extract volume and environment information from pods
	for _, pod := range pods.Items {
		for _, container := range pod.Spec.Containers {
			for _, env := range container.Env {
				if env.ValueFrom != nil && env.ValueFrom.SecretKeyRef != nil {
					envSecrets = append(envSecrets, env.ValueFrom.SecretKeyRef.Name)
				}
			}
			for _, envFrom := range container.EnvFrom {
				if envFrom.SecretRef != nil {
					envSecrets2 = append(envSecrets2, envFrom.SecretRef.Name)
				}
			}
		}

		for _, initContainer := range pod.Spec.InitContainers {
			for _, env := range initContainer.Env {
				if env.ValueFrom != nil && env.ValueFrom.SecretKeyRef != nil {
					initContainerEnvSecrets = append(initContainerEnvSecrets, env.ValueFrom.SecretKeyRef.Name)
				}
			}
			for _, envFrom := range initContainer.EnvFrom {
				if envFrom.SecretRef != nil {
					initContainerEnvSecrets = append(initContainerEnvSecrets, envFrom.SecretRef.Name)
				}
			}
		}

		for _, container := range pod.Spec.EphemeralContainers {
			for _, env := range container.Env {
				if env.ValueFrom != nil && env.ValueFrom.SecretKeyRef != nil {
					envSecrets = append(envSecrets, env.ValueFrom.SecretKeyRef.Name)
				}
			}
			for _, envFrom := range container.EnvFrom {
				if envFrom.SecretRef != nil {
					envSecrets2 = append(envSecrets2, envFrom.SecretRef.Name)
				}
			}
		}

		for _, volume := range pod.Spec.Volumes {
			if volume.Secret != nil {
				volumeSecrets = append(volumeSecrets, volume.Secret.SecretName)
			}
			if volume.CSI != nil && volume.CSI.NodePublishSecretRef != nil {
				volumeSecrets = append(volumeSecrets, volume.CSI.NodePublishSecretRef.Name)
			}
			if volume.Projected != nil && volume.Projected.Sources != nil {
				for _, projectedResource := range volume.Projected.Sources {
					if projectedResource.Secret != nil {
						volumeSecrets = append(volumeSecrets, projectedResource.Secret.Name)
					}
				}
			}
		}

		if pod.Spec.ImagePullSecrets != nil {
			for _, secret := range pod.Spec.ImagePullSecrets {
				pullSecrets = append(pullSecrets, secret.Name)
			}
		}
	}

	tlsSecrets, err := retrieveIngressTLS(ctx, clientset, namespace)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, err
	}

	return envSecrets, envSecrets2, volumeSecrets, initContainerEnvSecrets, pullSecrets, tlsSecrets, nil
}

func retrieveSecretNames(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options) ([]string, []core.ResourceInfo, error) {
	secrets, err := clientset.CoreV1().Secrets(namespace).List(filterOpts.RequestContext(), metav1.ListOptions{LabelSelector: filterOpts.IncludeLabels})
	if err != nil {
		return nil, nil, err
	}

	config, err := core.UnmarshalConfig(secretsConfig)
	if err != nil {
		return nil, nil, err
	}

	names := make([]string, 0, len(secrets.Items))
	unusedSecretNames, err := core.FindUnused(secrets.Items, core.CommonChecks{FilterOpts: filterOpts, Exceptions: config.ExceptionSecrets}, func(secret *corev1.Secret) (string, bool, error) {
		if !slices.Contains(exceptionSecretTypes, string(secret.Type)) {
			names = append(names, secret.Name)
		}
		return "", false, nil
	})
	if err != nil {
		return nil, nil, err
	}

	return names, unusedSecretNames, nil
}

// processNamespaceSecret reports the unused Secrets of namespace. pvSecrets are
// the Secrets of namespace referenced by PersistentVolumes, see
// retrievePersistentVolumeSecrets.
func processNamespaceSecret(clientset kubernetes.Interface, monitorRefs *serviceMonitorReferences, namespace string, pvSecrets []string, filterOpts *filters.Options, opts common.Opts) ([]core.ResourceInfo, error) {
	envSecrets, envSecrets2, volumeSecrets, initContainerEnvSecrets, pullSecrets, tlsSecrets, err := retrieveUsedSecret(filterOpts.RequestContext(), clientset, namespace)
	if err != nil {
		return nil, err
	}

	envSecrets = core.RemoveDuplicatesAndSort(envSecrets)
	envSecrets2 = core.RemoveDuplicatesAndSort(envSecrets2)
	volumeSecrets = core.RemoveDuplicatesAndSort(volumeSecrets)
	initContainerEnvSecrets = core.RemoveDuplicatesAndSort(initContainerEnvSecrets)
	pullSecrets = core.RemoveDuplicatesAndSort(pullSecrets)
	tlsSecrets = core.RemoveDuplicatesAndSort(tlsSecrets)

	refs, err := monitorRefs.get(namespace)
	if err != nil {
		return nil, err
	}

	secretNames, unusedSecretNames, err := retrieveSecretNames(clientset, namespace, filterOpts)
	if err != nil {
		return nil, err
	}

	var usedSecrets []string
	slicesToAppend := [][]string{
		envSecrets,
		envSecrets2,
		volumeSecrets,
		pullSecrets,
		tlsSecrets,
		initContainerEnvSecrets,
		pvSecrets,
		refs.secrets,
	}

	for _, slice := range slicesToAppend {
		usedSecrets = append(usedSecrets, slice...)
	}

	diff := core.Unreferenced(usedSecrets, secretNames, "Secret is not used in any pod, container, or ingress")
	diff = append(diff, unusedSecretNames...)

	return core.DeleteUnused("Secret", diff, clientset, namespace, filterOpts, opts), nil
}

func GetUnusedSecrets(filterOpts *filters.Options, clientset kubernetes.Interface, dynamicClient dynamic.Interface, outputFormat string, opts common.Opts) (string, error) {
	pvSecrets, err := retrievePersistentVolumeSecrets(filterOpts.RequestContext(), clientset)
	if err != nil {
		return "", err
	}

	monitorRefs := newServiceMonitorReferences(filterOpts.RequestContext(), dynamicClient)
	scan := func(clientset kubernetes.Interface, namespace string, filterOpts *filters.Options, opts common.Opts) ([]core.ResourceInfo, error) {
		return processNamespaceSecret(clientset, monitorRefs, namespace, pvSecrets[namespace], filterOpts, opts)
	}
	return core.GetUnusedNamespaced("Secret", scan, filterOpts, clientset, outputFormat, opts)
}
