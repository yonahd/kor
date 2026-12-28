package core

import (
	"context"
	"fmt"
	"os"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	policyv1 "k8s.io/api/policy/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	schedulingv1 "k8s.io/api/scheduling/v1"
	storagev1 "k8s.io/api/storage/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

func DeleteResourceCmd(ctx context.Context) map[string]func(clientset kubernetes.Interface, namespace, name string) error {
	var deleteResourceApiMap = map[string]func(clientset kubernetes.Interface, namespace, name string) error{
		"ConfigMap": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.CoreV1().ConfigMaps(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		"Secret": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.CoreV1().Secrets(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		"Service": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.CoreV1().Services(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		"Deployment": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.AppsV1().Deployments(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		"HPA": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.AutoscalingV2().HorizontalPodAutoscalers(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		"Ingress": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.NetworkingV1().Ingresses(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		"PDB": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.PolicyV1().PodDisruptionBudgets(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		"Role": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.RbacV1().Roles(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		"ClusterRole": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.RbacV1().ClusterRoles().Delete(ctx, name, metav1.DeleteOptions{})
		},
		"ClusterRoleBinding": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.RbacV1().ClusterRoleBindings().Delete(ctx, name, metav1.DeleteOptions{})
		},
		"PVC": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.CoreV1().PersistentVolumeClaims(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		"StatefulSet": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.AppsV1().StatefulSets(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		"ServiceAccount": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.CoreV1().ServiceAccounts(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		"PV": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.CoreV1().PersistentVolumes().Delete(ctx, name, metav1.DeleteOptions{})
		},
		"Pod": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.CoreV1().Pods(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		"Job": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.BatchV1().Jobs(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		"ReplicaSet": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.AppsV1().ReplicaSets(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		"DaemonSet": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.AppsV1().DaemonSets(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		"StorageClass": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.StorageV1().StorageClasses().Delete(ctx, name, metav1.DeleteOptions{})
		},
		"NetworkPolicy": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.NetworkingV1().NetworkPolicies(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		"RoleBinding": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.RbacV1().RoleBindings(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		"VolumeAttachment": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.StorageV1().VolumeAttachments().Delete(ctx, name, metav1.DeleteOptions{})
		},
		"PriorityClass": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.SchedulingV1().PriorityClasses().Delete(ctx, name, metav1.DeleteOptions{})
		},
	}

	return deleteResourceApiMap
}

// deleteResourceType maps the type name used in the results (for example "Pvc")
// to the key DeleteResource knows (for example "PVC"). It reports false for
// types that cannot be deleted, such as "Crd".
func DeleteResourceType(ctx context.Context, resourceType string) (string, bool) {
	for deletable := range DeleteResourceCmd(ctx) {
		if strings.EqualFold(deletable, resourceType) {
			return deletable, true
		}
	}
	return resourceType, false
}

// ObjectClient reads and changes the objects of one resource type in one namespace.
// It lets the deletion flow work on both built-in and custom resources.
type ObjectClient interface {
	Get(ctx context.Context, name string) (metav1.Object, error)
	Update(ctx context.Context, object metav1.Object) error
	Delete(ctx context.Context, name string) error
}

// builtinClient is the ObjectClient of the types DeleteResourceCmd knows.
type builtinClient struct {
	clientset    kubernetes.Interface
	namespace    string
	resourceType string
}

func (c builtinClient) Get(ctx context.Context, name string) (metav1.Object, error) {
	resource, err := getResource(ctx, c.clientset, c.namespace, c.resourceType, name)
	if err != nil {
		return nil, err
	}
	object, ok := resource.(metav1.Object)
	if !ok {
		return nil, fmt.Errorf("unexpected object for resource type: %s", c.resourceType)
	}
	return object, nil
}

func (c builtinClient) Update(ctx context.Context, object metav1.Object) error {
	_, err := updateResource(ctx, c.clientset, c.namespace, c.resourceType, object)
	return err
}

func (c builtinClient) Delete(ctx context.Context, name string) error {
	deleteFunc, exists := DeleteResourceCmd(ctx)[c.resourceType]
	if !exists {
		return fmt.Errorf("resource type '%s' is not supported", c.resourceType)
	}
	return deleteFunc(c.clientset, c.namespace, name)
}

func FlagResource(ctx context.Context, clientset kubernetes.Interface, namespace, resourceType, resourceName string) error {
	return flagObject(ctx, builtinClient{clientset, namespace, resourceType}, resourceName)
}

func flagObject(ctx context.Context, client ObjectClient, name string) error {
	object, err := client.Get(ctx, name)
	if err != nil {
		return err
	}

	labels := object.GetLabels()
	if labels == nil {
		labels = make(map[string]string)
	}
	labels["kor/used"] = "true"
	object.SetLabels(labels)

	return client.Update(ctx, object)
}

func updateResource(ctx context.Context, clientset kubernetes.Interface, namespace, resourceType string, resource interface{}) (interface{}, error) {
	switch resourceType {
	case "ConfigMap":
		return clientset.CoreV1().ConfigMaps(namespace).Update(ctx, resource.(*corev1.ConfigMap), metav1.UpdateOptions{})
	case "Secret":
		return clientset.CoreV1().Secrets(namespace).Update(ctx, resource.(*corev1.Secret), metav1.UpdateOptions{})
	case "Service":
		return clientset.CoreV1().Services(namespace).Update(ctx, resource.(*corev1.Service), metav1.UpdateOptions{})
	case "Deployment":
		return clientset.AppsV1().Deployments(namespace).Update(ctx, resource.(*appsv1.Deployment), metav1.UpdateOptions{})
	case "HPA":
		return clientset.AutoscalingV2().HorizontalPodAutoscalers(namespace).Update(ctx, resource.(*autoscalingv2.HorizontalPodAutoscaler), metav1.UpdateOptions{})
	case "Ingress":
		return clientset.NetworkingV1().Ingresses(namespace).Update(ctx, resource.(*networkingv1.Ingress), metav1.UpdateOptions{})
	case "PDB":
		return clientset.PolicyV1().PodDisruptionBudgets(namespace).Update(ctx, resource.(*policyv1.PodDisruptionBudget), metav1.UpdateOptions{})
	case "Role":
		return clientset.RbacV1().Roles(namespace).Update(ctx, resource.(*rbacv1.Role), metav1.UpdateOptions{})
	case "ClusterRole":
		return clientset.RbacV1().ClusterRoles().Update(ctx, resource.(*rbacv1.ClusterRole), metav1.UpdateOptions{})
	case "ClusterRoleBinding":
		return clientset.RbacV1().ClusterRoleBindings().Update(ctx, resource.(*rbacv1.ClusterRoleBinding), metav1.UpdateOptions{})
	case "PVC":
		return clientset.CoreV1().PersistentVolumeClaims(namespace).Update(ctx, resource.(*corev1.PersistentVolumeClaim), metav1.UpdateOptions{})
	case "StatefulSet":
		return clientset.AppsV1().StatefulSets(namespace).Update(ctx, resource.(*appsv1.StatefulSet), metav1.UpdateOptions{})
	case "ServiceAccount":
		return clientset.CoreV1().ServiceAccounts(namespace).Update(ctx, resource.(*corev1.ServiceAccount), metav1.UpdateOptions{})
	case "PV":
		return clientset.CoreV1().PersistentVolumes().Update(ctx, resource.(*corev1.PersistentVolume), metav1.UpdateOptions{})
	case "Pod":
		return clientset.CoreV1().Pods(namespace).Update(ctx, resource.(*corev1.Pod), metav1.UpdateOptions{})
	case "Job":
		return clientset.BatchV1().Jobs(namespace).Update(ctx, resource.(*batchv1.Job), metav1.UpdateOptions{})
	case "ReplicaSet":
		return clientset.AppsV1().ReplicaSets(namespace).Update(ctx, resource.(*appsv1.ReplicaSet), metav1.UpdateOptions{})
	case "DaemonSet":
		return clientset.AppsV1().DaemonSets(namespace).Update(ctx, resource.(*appsv1.DaemonSet), metav1.UpdateOptions{})
	case "StorageClass":
		return clientset.StorageV1().StorageClasses().Update(ctx, resource.(*storagev1.StorageClass), metav1.UpdateOptions{})
	case "NetworkPolicy":
		return clientset.NetworkingV1().NetworkPolicies(namespace).Update(ctx, resource.(*networkingv1.NetworkPolicy), metav1.UpdateOptions{})
	case "RoleBinding":
		return clientset.RbacV1().RoleBindings(namespace).Update(ctx, resource.(*rbacv1.RoleBinding), metav1.UpdateOptions{})
	case "VolumeAttachment":
		return clientset.StorageV1().VolumeAttachments().Update(ctx, resource.(*storagev1.VolumeAttachment), metav1.UpdateOptions{})
	case "PriorityClass":
		return clientset.SchedulingV1().PriorityClasses().Update(ctx, resource.(*schedulingv1.PriorityClass), metav1.UpdateOptions{})
	}
	return nil, fmt.Errorf("resource type '%s' is not supported", resourceType)
}

func getResource(ctx context.Context, clientset kubernetes.Interface, namespace, resourceType, resourceName string) (interface{}, error) {
	switch resourceType {
	case "ConfigMap":
		return clientset.CoreV1().ConfigMaps(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case "Secret":
		return clientset.CoreV1().Secrets(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case "Service":
		return clientset.CoreV1().Services(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case "Deployment":
		return clientset.AppsV1().Deployments(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case "HPA":
		return clientset.AutoscalingV2().HorizontalPodAutoscalers(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case "Ingress":
		return clientset.NetworkingV1().Ingresses(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case "PDB":
		return clientset.PolicyV1().PodDisruptionBudgets(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case "Role":
		return clientset.RbacV1().Roles(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case "ClusterRole":
		return clientset.RbacV1().ClusterRoles().Get(ctx, resourceName, metav1.GetOptions{})
	case "ClusterRoleBinding":
		return clientset.RbacV1().ClusterRoleBindings().Get(ctx, resourceName, metav1.GetOptions{})
	case "PVC":
		return clientset.CoreV1().PersistentVolumeClaims(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case "StatefulSet":
		return clientset.AppsV1().StatefulSets(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case "ServiceAccount":
		return clientset.CoreV1().ServiceAccounts(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case "PV":
		return clientset.CoreV1().PersistentVolumes().Get(ctx, resourceName, metav1.GetOptions{})
	case "Pod":
		return clientset.CoreV1().Pods(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case "Job":
		return clientset.BatchV1().Jobs(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case "ReplicaSet":
		return clientset.AppsV1().ReplicaSets(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case "DaemonSet":
		return clientset.AppsV1().DaemonSets(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case "StorageClass":
		return clientset.StorageV1().StorageClasses().Get(ctx, resourceName, metav1.GetOptions{})
	case "NetworkPolicy":
		return clientset.NetworkingV1().NetworkPolicies(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case "RoleBinding":
		return clientset.RbacV1().RoleBindings(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case "VolumeAttachment":
		return clientset.StorageV1().VolumeAttachments().Get(ctx, resourceName, metav1.GetOptions{})
	case "PriorityClass":
		return clientset.SchedulingV1().PriorityClasses().Get(ctx, resourceName, metav1.GetOptions{})
	}
	return nil, fmt.Errorf("resource type '%s' is not supported", resourceType)
}

func DeleteResource(ctx context.Context, diff []ResourceInfo, clientset kubernetes.Interface, namespace, resourceType string, noInteractive bool) ([]ResourceInfo, error) {
	if _, exists := DeleteResourceCmd(ctx)[resourceType]; !exists {
		for _, resource := range diff {
			fmt.Printf("Resource type '%s' is not supported\n", resource.Name)
		}
		return []ResourceInfo{}, nil
	}
	return DeleteObjects(ctx, diff, builtinClient{clientset, namespace, resourceType}, namespace, resourceType, noInteractive)
}

// DeleteObjects deletes the reported resources through client and returns the
// entries to show in their place.
func DeleteObjects(ctx context.Context, diff []ResourceInfo, client ObjectClient, namespace, resourceType string, noInteractive bool) ([]ResourceInfo, error) {
	deletedDiff := []ResourceInfo{}

	for i, resource := range diff {
		// Deleting an object that is already terminating does nothing, so objects
		// stuck on finalizers get their finalizers cleared instead. The reason is
		// only a hint (a Job condition message can carry the same text), so the
		// live object decides. Only a successful read that shows the object is not
		// stuck falls back to the ordinary delete.
		var stuckObj metav1.Object
		if resource.Reason == PendingDeletionReason {
			object, err := client.Get(ctx, resource.Name)
			switch {
			case apierrors.IsNotFound(err):
				fmt.Printf("%s %s in namespace %s is already gone\n", resourceType, resource.Name, namespace)
				continue
			case err != nil:
				fmt.Fprintf(os.Stderr, "Failed to read %s %s in namespace %s: %v\n", resourceType, resource.Name, namespace, err)
				deletedDiff = append(deletedDiff, resource)
				continue
			}
			if CheckFinalizers(object.GetFinalizers(), object.GetDeletionTimestamp()) {
				stuckObj = object
			}
		}
		pendingDeletion := stuckObj != nil

		if !noInteractive {
			// Interrupted: ask nothing more, leave the remaining entries as reported.
			if err := ctx.Err(); err != nil {
				return append(deletedDiff, diff[i:]...), err
			}
			if pendingDeletion {
				fmt.Printf("Do you want to remove the finalizers of %s %s in namespace %s so its pending deletion can complete? (Y/N): ", resourceType, resource.Name, namespace)
			} else {
				fmt.Printf("Do you want to delete %s %s in namespace %s? (Y/N): ", resourceType, resource.Name, namespace)
			}
			confirmation, err := readAnswer(ctx)
			if err != nil {
				if ctx.Err() != nil {
					// Interrupted: leave this and the remaining entries as reported.
					return append(deletedDiff, diff[i:]...), ctx.Err()
				}
				fmt.Fprintf(os.Stderr, "Failed to read input: %v\n", err)
				continue
			}

			if strings.ToLower(confirmation) != "y" && strings.ToLower(confirmation) != "yes" {
				deletedDiff = append(deletedDiff, resource)

				if err := ctx.Err(); err != nil {
					return append(deletedDiff, diff[i+1:]...), err
				}
				fmt.Printf("Do you want flag the resource %s %s in namespace %s as In Use? (Y/N): ", resourceType, resource.Name, namespace)
				inUse, err := readAnswer(ctx)
				if err != nil {
					if ctx.Err() != nil {
						return append(deletedDiff, diff[i+1:]...), ctx.Err()
					}
					fmt.Fprintf(os.Stderr, "Failed to read input: %v\n", err)
					continue
				}

				if strings.ToLower(inUse) == "y" || strings.ToLower(inUse) == "yes" {
					if err := flagObject(ctx, client, resource.Name); err != nil {
						fmt.Fprintf(os.Stderr, "Failed to flag resource %s %s in namespace %s as In Use: %v\n", resourceType, resource.Name, namespace, err)
					}
					continue
				}
				continue
			}
		}

		if pendingDeletion {
			fmt.Printf("Removing finalizers of %s %s in namespace %s\n", resourceType, resource.Name, namespace)
			// The object still carries the resourceVersion it was read with, so the
			// API server rejects the update if it changed or was replaced since.
			stuckObj.SetFinalizers(nil)
			if err := client.Update(ctx, stuckObj); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to remove finalizers of %s %s in namespace %s: %v\n", resourceType, resource.Name, namespace, err)
				// An object that is gone needs no entry, anything else stays visible as reported.
				if !apierrors.IsNotFound(err) {
					deletedDiff = append(deletedDiff, resource)
				}
				continue
			}
		} else {
			fmt.Printf("Deleting %s %s in namespace %s\n", resourceType, resource.Name, namespace)
			if err := client.Delete(ctx, resource.Name); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to delete %s %s in namespace %s: %v\n", resourceType, resource.Name, namespace, err)
				continue
			}
		}
		deletedResource := resource
		deletedResource.Name += "-DELETED"
		deletedDiff = append(deletedDiff, deletedResource)
	}

	return deletedDiff, nil
}

// readAnswer reads one answer to a Y/N prompt from stdin. It stops waiting
// once ctx is cancelled and returns ctx.Err(), so SIGINT/SIGTERM at the
// prompt ends the run instead of leaving kor blocked on input.
func readAnswer(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	in := os.Stdin
	type answer struct {
		text string
		err  error
	}
	answers := make(chan answer, 1)
	go func() {
		var text string
		_, err := fmt.Fscanf(in, "%s\n", &text)
		answers <- answer{text, err}
	}()
	select {
	case a := <-answers:
		return a.text, a.err
	case <-ctx.Done():
		fmt.Println() // end the prompt line
		return "", ctx.Err()
	}
}
