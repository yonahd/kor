package kor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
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
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
)

func DeleteResourceCmd() map[string]func(clientset kubernetes.Interface, namespace, name string) error {
	var deleteResourceApiMap = map[string]func(clientset kubernetes.Interface, namespace, name string) error{
		"ConfigMap": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.CoreV1().ConfigMaps(namespace).Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
		"Secret": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.CoreV1().Secrets(namespace).Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
		"Service": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.CoreV1().Services(namespace).Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
		"Deployment": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.AppsV1().Deployments(namespace).Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
		"HPA": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.AutoscalingV2().HorizontalPodAutoscalers(namespace).Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
		"Ingress": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.NetworkingV1().Ingresses(namespace).Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
		"PDB": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.PolicyV1().PodDisruptionBudgets(namespace).Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
		"Role": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.RbacV1().Roles(namespace).Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
		"ClusterRole": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.RbacV1().ClusterRoles().Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
		"ClusterRoleBinding": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.RbacV1().ClusterRoleBindings().Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
		"PVC": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.CoreV1().PersistentVolumeClaims(namespace).Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
		"StatefulSet": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.AppsV1().StatefulSets(namespace).Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
		"ServiceAccount": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.CoreV1().ServiceAccounts(namespace).Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
		"PV": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.CoreV1().PersistentVolumes().Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
		"Pod": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.CoreV1().Pods(namespace).Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
		"Job": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.BatchV1().Jobs(namespace).Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
		"ReplicaSet": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.AppsV1().ReplicaSets(namespace).Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
		"DaemonSet": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.AppsV1().DaemonSets(namespace).Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
		"StorageClass": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.StorageV1().StorageClasses().Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
		"NetworkPolicy": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.NetworkingV1().NetworkPolicies(namespace).Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
		"RoleBinding": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.RbacV1().RoleBindings(namespace).Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
		"VolumeAttachment": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.StorageV1().VolumeAttachments().Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
		"PriorityClass": func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.SchedulingV1().PriorityClasses().Delete(context.TODO(), name, metav1.DeleteOptions{})
		},
	}

	return deleteResourceApiMap
}

// patchResourceCmd maps each resource type that can be deleted to a typed merge
// patch call. Every entry uses the same API group and version as the collector
// that lists the type.
func patchResourceCmd() map[string]func(clientset kubernetes.Interface, namespace, name string, patch []byte) error {
	return map[string]func(clientset kubernetes.Interface, namespace, name string, patch []byte) error{
		"ConfigMap": func(clientset kubernetes.Interface, namespace, name string, patch []byte) error {
			_, err := clientset.CoreV1().ConfigMaps(namespace).Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
		"Secret": func(clientset kubernetes.Interface, namespace, name string, patch []byte) error {
			_, err := clientset.CoreV1().Secrets(namespace).Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
		"Service": func(clientset kubernetes.Interface, namespace, name string, patch []byte) error {
			_, err := clientset.CoreV1().Services(namespace).Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
		"Deployment": func(clientset kubernetes.Interface, namespace, name string, patch []byte) error {
			_, err := clientset.AppsV1().Deployments(namespace).Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
		"HPA": func(clientset kubernetes.Interface, namespace, name string, patch []byte) error {
			_, err := clientset.AutoscalingV2().HorizontalPodAutoscalers(namespace).Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
		"Ingress": func(clientset kubernetes.Interface, namespace, name string, patch []byte) error {
			_, err := clientset.NetworkingV1().Ingresses(namespace).Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
		"PDB": func(clientset kubernetes.Interface, namespace, name string, patch []byte) error {
			_, err := clientset.PolicyV1().PodDisruptionBudgets(namespace).Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
		"Role": func(clientset kubernetes.Interface, namespace, name string, patch []byte) error {
			_, err := clientset.RbacV1().Roles(namespace).Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
		"ClusterRole": func(clientset kubernetes.Interface, _, name string, patch []byte) error {
			_, err := clientset.RbacV1().ClusterRoles().Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
		"ClusterRoleBinding": func(clientset kubernetes.Interface, _, name string, patch []byte) error {
			_, err := clientset.RbacV1().ClusterRoleBindings().Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
		"PVC": func(clientset kubernetes.Interface, namespace, name string, patch []byte) error {
			_, err := clientset.CoreV1().PersistentVolumeClaims(namespace).Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
		"StatefulSet": func(clientset kubernetes.Interface, namespace, name string, patch []byte) error {
			_, err := clientset.AppsV1().StatefulSets(namespace).Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
		"ServiceAccount": func(clientset kubernetes.Interface, namespace, name string, patch []byte) error {
			_, err := clientset.CoreV1().ServiceAccounts(namespace).Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
		"PV": func(clientset kubernetes.Interface, _, name string, patch []byte) error {
			_, err := clientset.CoreV1().PersistentVolumes().Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
		"Pod": func(clientset kubernetes.Interface, namespace, name string, patch []byte) error {
			_, err := clientset.CoreV1().Pods(namespace).Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
		"Job": func(clientset kubernetes.Interface, namespace, name string, patch []byte) error {
			_, err := clientset.BatchV1().Jobs(namespace).Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
		"ReplicaSet": func(clientset kubernetes.Interface, namespace, name string, patch []byte) error {
			_, err := clientset.AppsV1().ReplicaSets(namespace).Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
		"DaemonSet": func(clientset kubernetes.Interface, namespace, name string, patch []byte) error {
			_, err := clientset.AppsV1().DaemonSets(namespace).Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
		"StorageClass": func(clientset kubernetes.Interface, _, name string, patch []byte) error {
			_, err := clientset.StorageV1().StorageClasses().Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
		"NetworkPolicy": func(clientset kubernetes.Interface, namespace, name string, patch []byte) error {
			_, err := clientset.NetworkingV1().NetworkPolicies(namespace).Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
		"RoleBinding": func(clientset kubernetes.Interface, namespace, name string, patch []byte) error {
			_, err := clientset.RbacV1().RoleBindings(namespace).Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
		"VolumeAttachment": func(clientset kubernetes.Interface, _, name string, patch []byte) error {
			_, err := clientset.StorageV1().VolumeAttachments().Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
		"PriorityClass": func(clientset kubernetes.Interface, _, name string, patch []byte) error {
			_, err := clientset.SchedulingV1().PriorityClasses().Patch(context.TODO(), name, types.MergePatchType, patch, metav1.PatchOptions{})
			return err
		},
	}
}

func FlagDynamicResource(dynamicClient dynamic.Interface, namespace string, gvr schema.GroupVersionResource, resourceName string) error {
	resource, err := dynamicClient.
		Resource(gvr).
		Namespace(namespace).
		Get(context.TODO(), resourceName, metav1.GetOptions{})
	if err != nil {
		return err
	}

	labels := resource.GetLabels()
	if labels == nil {
		labels = make(map[string]string)
	}
	labels["kor/used"] = "true"
	resource.SetLabels(labels)
	_, err = dynamicClient.
		Resource(gvr).
		Namespace(namespace).
		Update(context.TODO(), resource, metav1.UpdateOptions{})
	return err
}

func FlagResource(clientset kubernetes.Interface, namespace, resourceType, resourceName string) error {
	resource, err := getResource(clientset, namespace, resourceType, resourceName)
	if err != nil {
		return err
	}

	labelField := reflect.ValueOf(resource).Elem().FieldByName("Labels")
	if labelField.IsValid() {
		labels := labelField.Interface().(map[string]string)
		if labels == nil {
			labels = make(map[string]string)
		}
		labels["kor/used"] = "true"
		labelField.Set(reflect.ValueOf(labels))
	} else {
		return fmt.Errorf("unable to set labels for resource type: %s", resourceType)
	}

	_, err = updateResource(clientset, namespace, resourceType, resource)
	return err
}

func updateResource(clientset kubernetes.Interface, namespace, resourceType string, resource interface{}) (interface{}, error) {
	switch resourceType {
	case "ConfigMap":
		return clientset.CoreV1().ConfigMaps(namespace).Update(context.TODO(), resource.(*corev1.ConfigMap), metav1.UpdateOptions{})
	case "Secret":
		return clientset.CoreV1().Secrets(namespace).Update(context.TODO(), resource.(*corev1.Secret), metav1.UpdateOptions{})
	case "Service":
		return clientset.CoreV1().Services(namespace).Update(context.TODO(), resource.(*corev1.Service), metav1.UpdateOptions{})
	case "Deployment":
		return clientset.AppsV1().Deployments(namespace).Update(context.TODO(), resource.(*appsv1.Deployment), metav1.UpdateOptions{})
	case "HPA":
		return clientset.AutoscalingV2().HorizontalPodAutoscalers(namespace).Update(context.TODO(), resource.(*autoscalingv2.HorizontalPodAutoscaler), metav1.UpdateOptions{})
	case "Ingress":
		return clientset.NetworkingV1().Ingresses(namespace).Update(context.TODO(), resource.(*networkingv1.Ingress), metav1.UpdateOptions{})
	case "PDB":
		return clientset.PolicyV1().PodDisruptionBudgets(namespace).Update(context.TODO(), resource.(*policyv1.PodDisruptionBudget), metav1.UpdateOptions{})
	case "Role":
		return clientset.RbacV1().Roles(namespace).Update(context.TODO(), resource.(*rbacv1.Role), metav1.UpdateOptions{})
	case "ClusterRole":
		return clientset.RbacV1().ClusterRoles().Update(context.TODO(), resource.(*rbacv1.ClusterRole), metav1.UpdateOptions{})
	case "ClusterRoleBinding":
		return clientset.RbacV1().ClusterRoleBindings().Update(context.TODO(), resource.(*rbacv1.ClusterRoleBinding), metav1.UpdateOptions{})
	case "PVC":
		return clientset.CoreV1().PersistentVolumeClaims(namespace).Update(context.TODO(), resource.(*corev1.PersistentVolumeClaim), metav1.UpdateOptions{})
	case "StatefulSet":
		return clientset.AppsV1().StatefulSets(namespace).Update(context.TODO(), resource.(*appsv1.StatefulSet), metav1.UpdateOptions{})
	case "ServiceAccount":
		return clientset.CoreV1().ServiceAccounts(namespace).Update(context.TODO(), resource.(*corev1.ServiceAccount), metav1.UpdateOptions{})
	case "PV":
		return clientset.CoreV1().PersistentVolumes().Update(context.TODO(), resource.(*corev1.PersistentVolume), metav1.UpdateOptions{})
	case "Pod":
		return clientset.CoreV1().Pods(namespace).Update(context.TODO(), resource.(*corev1.Pod), metav1.UpdateOptions{})
	case "Job":
		return clientset.BatchV1().Jobs(namespace).Update(context.TODO(), resource.(*batchv1.Job), metav1.UpdateOptions{})
	case "ReplicaSet":
		return clientset.AppsV1().ReplicaSets(namespace).Update(context.TODO(), resource.(*appsv1.ReplicaSet), metav1.UpdateOptions{})
	case "DaemonSet":
		return clientset.AppsV1().DaemonSets(namespace).Update(context.TODO(), resource.(*appsv1.DaemonSet), metav1.UpdateOptions{})
	case "StorageClass":
		return clientset.StorageV1().StorageClasses().Update(context.TODO(), resource.(*storagev1.StorageClass), metav1.UpdateOptions{})
	case "NetworkPolicy":
		return clientset.NetworkingV1().NetworkPolicies(namespace).Update(context.TODO(), resource.(*networkingv1.NetworkPolicy), metav1.UpdateOptions{})
	case "RoleBinding":
		return clientset.RbacV1().RoleBindings(namespace).Update(context.TODO(), resource.(*rbacv1.RoleBinding), metav1.UpdateOptions{})
	case "VolumeAttachment":
		return clientset.StorageV1().VolumeAttachments().Update(context.TODO(), resource.(*storagev1.VolumeAttachment), metav1.UpdateOptions{})
	case "PriorityClass":
		return clientset.SchedulingV1().PriorityClasses().Update(context.TODO(), resource.(*schedulingv1.PriorityClass), metav1.UpdateOptions{})
	}
	return nil, fmt.Errorf("resource type '%s' is not supported", resourceType)
}

func getResource(clientset kubernetes.Interface, namespace, resourceType, resourceName string) (interface{}, error) {
	switch resourceType {
	case "ConfigMap":
		return clientset.CoreV1().ConfigMaps(namespace).Get(context.TODO(), resourceName, metav1.GetOptions{})
	case "Secret":
		return clientset.CoreV1().Secrets(namespace).Get(context.TODO(), resourceName, metav1.GetOptions{})
	case "Service":
		return clientset.CoreV1().Services(namespace).Get(context.TODO(), resourceName, metav1.GetOptions{})
	case "Deployment":
		return clientset.AppsV1().Deployments(namespace).Get(context.TODO(), resourceName, metav1.GetOptions{})
	case "HPA":
		return clientset.AutoscalingV2().HorizontalPodAutoscalers(namespace).Get(context.TODO(), resourceName, metav1.GetOptions{})
	case "Ingress":
		return clientset.NetworkingV1().Ingresses(namespace).Get(context.TODO(), resourceName, metav1.GetOptions{})
	case "PDB":
		return clientset.PolicyV1().PodDisruptionBudgets(namespace).Get(context.TODO(), resourceName, metav1.GetOptions{})
	case "Role":
		return clientset.RbacV1().Roles(namespace).Get(context.TODO(), resourceName, metav1.GetOptions{})
	case "ClusterRole":
		return clientset.RbacV1().ClusterRoles().Get(context.TODO(), resourceName, metav1.GetOptions{})
	case "ClusterRoleBinding":
		return clientset.RbacV1().ClusterRoleBindings().Get(context.TODO(), resourceName, metav1.GetOptions{})
	case "PVC":
		return clientset.CoreV1().PersistentVolumeClaims(namespace).Get(context.TODO(), resourceName, metav1.GetOptions{})
	case "StatefulSet":
		return clientset.AppsV1().StatefulSets(namespace).Get(context.TODO(), resourceName, metav1.GetOptions{})
	case "ServiceAccount":
		return clientset.CoreV1().ServiceAccounts(namespace).Get(context.TODO(), resourceName, metav1.GetOptions{})
	case "PV":
		return clientset.CoreV1().PersistentVolumes().Get(context.TODO(), resourceName, metav1.GetOptions{})
	case "Pod":
		return clientset.CoreV1().Pods(namespace).Get(context.TODO(), resourceName, metav1.GetOptions{})
	case "Job":
		return clientset.BatchV1().Jobs(namespace).Get(context.TODO(), resourceName, metav1.GetOptions{})
	case "ReplicaSet":
		return clientset.AppsV1().ReplicaSets(namespace).Get(context.TODO(), resourceName, metav1.GetOptions{})
	case "DaemonSet":
		return clientset.AppsV1().DaemonSets(namespace).Get(context.TODO(), resourceName, metav1.GetOptions{})
	case "StorageClass":
		return clientset.StorageV1().StorageClasses().Get(context.TODO(), resourceName, metav1.GetOptions{})
	case "NetworkPolicy":
		return clientset.NetworkingV1().NetworkPolicies(namespace).Get(context.TODO(), resourceName, metav1.GetOptions{})
	case "RoleBinding":
		return clientset.RbacV1().RoleBindings(namespace).Get(context.TODO(), resourceName, metav1.GetOptions{})
	case "VolumeAttachment":
		return clientset.StorageV1().VolumeAttachments().Get(context.TODO(), resourceName, metav1.GetOptions{})
	case "PriorityClass":
		return clientset.SchedulingV1().PriorityClasses().Get(context.TODO(), resourceName, metav1.GetOptions{})
	}
	return nil, fmt.Errorf("resource type '%s' is not supported", resourceType)
}

func DeleteResourceWithFinalizer(resources []ResourceInfo, dynamicClient dynamic.Interface, namespace string, gvr schema.GroupVersionResource, noInteractive bool) ([]ResourceInfo, error) {
	var remainingResources []ResourceInfo
	for _, resource := range resources {
		if !noInteractive {
			fmt.Printf("Do you want to delete %s %s in namespace %s? (Y/N): ", gvr.Resource, resource.Name, namespace)
			var confirmation string
			_, err := fmt.Scanf("%s", &confirmation)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Failed to read input: %v\n", err)
				continue
			}

			if strings.ToLower(confirmation) != "y" && strings.ToLower(confirmation) != "yes" {
				resource.Reason = "not deleted - user declined"
				remainingResources = append(remainingResources, resource)

				fmt.Printf("Do you want to flag the resource %s %s in namespace %s as In Use? (Y/N): ", gvr.Resource, resource.Name, namespace)
				var inUse string
				_, err = fmt.Scanf("%s", &inUse)
				if err != nil {
					fmt.Fprintf(os.Stderr, "Failed to read input: %v\n", err)
					continue
				}

				if strings.ToLower(inUse) == "y" || strings.ToLower(inUse) == "yes" {
					if err := FlagDynamicResource(dynamicClient, namespace, gvr, resource.Name); err != nil {
						fmt.Fprintf(os.Stderr, "Failed to flag resource %s %s in namespace %s as In Use: %v\n", gvr.Resource, resource.Name, namespace, err)
					} else {
						resource.Reason = "flagged as in use"
					}
				}
				continue
			}
		}

		fmt.Printf("Deleting %s %s in namespace %s\n", gvr.Resource, resource.Name, namespace)
		if _, err := dynamicClient.
			Resource(gvr).
			Namespace(namespace).
			Patch(context.TODO(), resource.Name, types.MergePatchType,
				[]byte(`{"metadata":{"finalizers":null}}`),
				metav1.PatchOptions{}); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to delete %s %s in namespace %s: %v\n", gvr.Resource, resource.Name, namespace, err)
			continue
		}
		resource.Name = resource.Name + "-DELETED"
		remainingResources = append(remainingResources, resource)
	}

	return remainingResources, nil
}

var (
	errNotPendingDeletion = errors.New("is not pending deletion on finalizers")
	errObjectReplaced     = errors.New("was replaced by another object with the same name")
)

// getPendingDeletion reads the live object. The boolean reports whether it is
// still terminating and still has finalizers. A failed read is returned as an
// error, so callers can tell an object that is not stuck from one that could
// not be read.
func getPendingDeletion(clientset kubernetes.Interface, namespace, resourceType, resourceName string) (metav1.Object, bool, error) {
	resource, err := getResource(clientset, namespace, resourceType, resourceName)
	if err != nil {
		return nil, false, err
	}

	object, ok := resource.(metav1.Object)
	if !ok {
		return nil, false, fmt.Errorf("unable to read metadata of resource type: %s", resourceType)
	}
	return object, CheckFinalizers(object.GetFinalizers(), object.GetDeletionTimestamp()), nil
}

// clearFinalizers removes all finalizers from a resource that is stuck in
// deletion with a metadata-only merge patch. The live object is read right
// before, and nothing is changed unless it is the object with the given UID and
// it is still terminating and still has finalizers. The patch carries the
// resourceVersion that was read, so the API server rejects it with a conflict
// if the object changed in the meantime.
func clearFinalizers(clientset kubernetes.Interface, namespace, resourceType, resourceName string, uid types.UID) error {
	patchFunc, exists := patchResourceCmd()[resourceType]
	if !exists {
		return fmt.Errorf("resource type '%s' is not supported", resourceType)
	}

	object, pending, err := getPendingDeletion(clientset, namespace, resourceType, resourceName)
	if err != nil {
		return err
	}
	if !pending {
		return fmt.Errorf("%s %s %w", resourceType, resourceName, errNotPendingDeletion)
	}
	if object.GetUID() != uid {
		return fmt.Errorf("%s %s %w", resourceType, resourceName, errObjectReplaced)
	}
	resourceVersion := object.GetResourceVersion()
	if resourceVersion == "" {
		return fmt.Errorf("%s %s has no resourceVersion to guard the patch with", resourceType, resourceName)
	}

	patch, err := json.Marshal(map[string]any{"metadata": map[string]any{
		"finalizers":      nil,
		"resourceVersion": resourceVersion,
	}})
	if err != nil {
		return err
	}
	return patchFunc(clientset, namespace, resourceName, patch)
}

func DeleteResource(diff []ResourceInfo, clientset kubernetes.Interface, namespace, resourceType string, noInteractive bool) ([]ResourceInfo, error) {
	deletedDiff := []ResourceInfo{}

	for _, resource := range diff {
		deleteFunc, exists := DeleteResourceCmd()[resourceType]
		if !exists {
			fmt.Printf("Resource type '%s' is not supported\n", resource.Name)
			continue
		}

		// Deleting an object that is already terminating does nothing, so objects
		// stuck on finalizers get their finalizers cleared instead. The reason is
		// only a hint (a Job condition message can carry the same text), so the
		// live object decides. Only a successful read that shows the object is not
		// stuck falls back to the ordinary delete.
		var stuck metav1.Object
		if resource.Reason == pendingDeletionReason {
			object, pending, err := getPendingDeletion(clientset, namespace, resourceType, resource.Name)
			switch {
			case apierrors.IsNotFound(err):
				fmt.Printf("%s %s in namespace %s is already gone\n", resourceType, resource.Name, namespace)
				continue
			case err != nil:
				fmt.Fprintf(os.Stderr, "Failed to read %s %s in namespace %s: %v\n", resourceType, resource.Name, namespace, err)
				deletedDiff = append(deletedDiff, resource)
				continue
			case pending:
				stuck = object
			}
		}
		pendingDeletion := stuck != nil

		if !noInteractive {
			if pendingDeletion {
				fmt.Printf("Do you want to remove the finalizers of %s %s in namespace %s so its pending deletion can complete? (Y/N): ", resourceType, resource.Name, namespace)
			} else {
				fmt.Printf("Do you want to delete %s %s in namespace %s? (Y/N): ", resourceType, resource.Name, namespace)
			}
			var confirmation string
			_, err := fmt.Scanf("%s\n", &confirmation)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Failed to read input: %v\n", err)
				continue
			}

			if strings.ToLower(confirmation) != "y" && strings.ToLower(confirmation) != "yes" {
				deletedDiff = append(deletedDiff, resource)

				fmt.Printf("Do you want flag the resource %s %s in namespace %s as In Use? (Y/N): ", resourceType, resource.Name, namespace)
				var inUse string
				_, err := fmt.Scanf("%s\n", &inUse)
				if err != nil {
					fmt.Fprintf(os.Stderr, "Failed to read input: %v\n", err)
					continue
				}

				if strings.ToLower(inUse) == "y" || strings.ToLower(inUse) == "yes" {
					if err := FlagResource(clientset, namespace, resourceType, resource.Name); err != nil {
						fmt.Fprintf(os.Stderr, "Failed to flag resource %s %s in namespace %s as In Use: %v\n", resourceType, resource.Name, namespace, err)
					}
					continue
				}
				continue
			}
		}

		if pendingDeletion {
			fmt.Printf("Removing finalizers of %s %s in namespace %s\n", resourceType, resource.Name, namespace)
			if err := clearFinalizers(clientset, namespace, resourceType, resource.Name, stuck.GetUID()); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to remove finalizers of %s %s in namespace %s: %v\n", resourceType, resource.Name, namespace, err)
				// An object that is gone needs no entry, anything else stays visible as reported.
				if !apierrors.IsNotFound(err) {
					deletedDiff = append(deletedDiff, resource)
				}
				continue
			}
		} else {
			fmt.Printf("Deleting %s %s in namespace %s\n", resourceType, resource.Name, namespace)
			if err := deleteFunc(clientset, namespace, resource.Name); err != nil {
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
