package kor

import (
	"context"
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
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"github.com/yonahd/kor/pkg/kinds"
)

func DeleteResourceCmd(ctx context.Context) map[kinds.Kind]func(clientset kubernetes.Interface, namespace, name string) error {
	var deleteResourceApiMap = map[kinds.Kind]func(clientset kubernetes.Interface, namespace, name string) error{
		kinds.ConfigMap: func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.CoreV1().ConfigMaps(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		kinds.Secret: func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.CoreV1().Secrets(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		kinds.Service: func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.CoreV1().Services(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		kinds.Deployment: func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.AppsV1().Deployments(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		kinds.HorizontalPodAutoscaler: func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.AutoscalingV2().HorizontalPodAutoscalers(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		kinds.Ingress: func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.NetworkingV1().Ingresses(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		kinds.PodDisruptionBudget: func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.PolicyV1().PodDisruptionBudgets(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		kinds.Role: func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.RbacV1().Roles(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		kinds.ClusterRole: func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.RbacV1().ClusterRoles().Delete(ctx, name, metav1.DeleteOptions{})
		},
		kinds.ClusterRoleBinding: func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.RbacV1().ClusterRoleBindings().Delete(ctx, name, metav1.DeleteOptions{})
		},
		kinds.PersistentVolumeClaim: func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.CoreV1().PersistentVolumeClaims(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		kinds.StatefulSet: func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.AppsV1().StatefulSets(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		kinds.ServiceAccount: func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.CoreV1().ServiceAccounts(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		kinds.PersistentVolume: func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.CoreV1().PersistentVolumes().Delete(ctx, name, metav1.DeleteOptions{})
		},
		kinds.Pod: func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.CoreV1().Pods(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		kinds.Job: func(clientset kubernetes.Interface, namespace, name string) error {
			// By default the API keeps the Pods of a deleted Job. Delete them too, like kubectl does.
			propagationPolicy := metav1.DeletePropagationBackground
			return clientset.BatchV1().Jobs(namespace).Delete(ctx, name, metav1.DeleteOptions{PropagationPolicy: &propagationPolicy})
		},
		kinds.ReplicaSet: func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.AppsV1().ReplicaSets(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		kinds.DaemonSet: func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.AppsV1().DaemonSets(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		kinds.StorageClass: func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.StorageV1().StorageClasses().Delete(ctx, name, metav1.DeleteOptions{})
		},
		kinds.NetworkPolicy: func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.NetworkingV1().NetworkPolicies(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		kinds.RoleBinding: func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.RbacV1().RoleBindings(namespace).Delete(ctx, name, metav1.DeleteOptions{})
		},
		kinds.VolumeAttachment: func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.StorageV1().VolumeAttachments().Delete(ctx, name, metav1.DeleteOptions{})
		},
		kinds.PriorityClass: func(clientset kubernetes.Interface, namespace, name string) error {
			return clientset.SchedulingV1().PriorityClasses().Delete(ctx, name, metav1.DeleteOptions{})
		},
	}

	return deleteResourceApiMap
}

func FlagResource(ctx context.Context, clientset kubernetes.Interface, namespace string, kind kinds.Kind, resourceName string) error {
	resource, err := getResource(ctx, clientset, namespace, kind, resourceName)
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
		return fmt.Errorf("unable to set labels for resource type: %s", kind.DisplayName())
	}

	_, err = updateResource(ctx, clientset, namespace, kind, resource)
	return err
}

func updateResource(ctx context.Context, clientset kubernetes.Interface, namespace string, kind kinds.Kind, resource interface{}) (interface{}, error) {
	switch kind {
	case kinds.ConfigMap:
		return clientset.CoreV1().ConfigMaps(namespace).Update(ctx, resource.(*corev1.ConfigMap), metav1.UpdateOptions{})
	case kinds.Secret:
		return clientset.CoreV1().Secrets(namespace).Update(ctx, resource.(*corev1.Secret), metav1.UpdateOptions{})
	case kinds.Service:
		return clientset.CoreV1().Services(namespace).Update(ctx, resource.(*corev1.Service), metav1.UpdateOptions{})
	case kinds.Deployment:
		return clientset.AppsV1().Deployments(namespace).Update(ctx, resource.(*appsv1.Deployment), metav1.UpdateOptions{})
	case kinds.HorizontalPodAutoscaler:
		return clientset.AutoscalingV2().HorizontalPodAutoscalers(namespace).Update(ctx, resource.(*autoscalingv2.HorizontalPodAutoscaler), metav1.UpdateOptions{})
	case kinds.Ingress:
		return clientset.NetworkingV1().Ingresses(namespace).Update(ctx, resource.(*networkingv1.Ingress), metav1.UpdateOptions{})
	case kinds.PodDisruptionBudget:
		return clientset.PolicyV1().PodDisruptionBudgets(namespace).Update(ctx, resource.(*policyv1.PodDisruptionBudget), metav1.UpdateOptions{})
	case kinds.Role:
		return clientset.RbacV1().Roles(namespace).Update(ctx, resource.(*rbacv1.Role), metav1.UpdateOptions{})
	case kinds.ClusterRole:
		return clientset.RbacV1().ClusterRoles().Update(ctx, resource.(*rbacv1.ClusterRole), metav1.UpdateOptions{})
	case kinds.ClusterRoleBinding:
		return clientset.RbacV1().ClusterRoleBindings().Update(ctx, resource.(*rbacv1.ClusterRoleBinding), metav1.UpdateOptions{})
	case kinds.PersistentVolumeClaim:
		return clientset.CoreV1().PersistentVolumeClaims(namespace).Update(ctx, resource.(*corev1.PersistentVolumeClaim), metav1.UpdateOptions{})
	case kinds.StatefulSet:
		return clientset.AppsV1().StatefulSets(namespace).Update(ctx, resource.(*appsv1.StatefulSet), metav1.UpdateOptions{})
	case kinds.ServiceAccount:
		return clientset.CoreV1().ServiceAccounts(namespace).Update(ctx, resource.(*corev1.ServiceAccount), metav1.UpdateOptions{})
	case kinds.PersistentVolume:
		return clientset.CoreV1().PersistentVolumes().Update(ctx, resource.(*corev1.PersistentVolume), metav1.UpdateOptions{})
	case kinds.Pod:
		return clientset.CoreV1().Pods(namespace).Update(ctx, resource.(*corev1.Pod), metav1.UpdateOptions{})
	case kinds.Job:
		return clientset.BatchV1().Jobs(namespace).Update(ctx, resource.(*batchv1.Job), metav1.UpdateOptions{})
	case kinds.ReplicaSet:
		return clientset.AppsV1().ReplicaSets(namespace).Update(ctx, resource.(*appsv1.ReplicaSet), metav1.UpdateOptions{})
	case kinds.DaemonSet:
		return clientset.AppsV1().DaemonSets(namespace).Update(ctx, resource.(*appsv1.DaemonSet), metav1.UpdateOptions{})
	case kinds.StorageClass:
		return clientset.StorageV1().StorageClasses().Update(ctx, resource.(*storagev1.StorageClass), metav1.UpdateOptions{})
	case kinds.NetworkPolicy:
		return clientset.NetworkingV1().NetworkPolicies(namespace).Update(ctx, resource.(*networkingv1.NetworkPolicy), metav1.UpdateOptions{})
	case kinds.RoleBinding:
		return clientset.RbacV1().RoleBindings(namespace).Update(ctx, resource.(*rbacv1.RoleBinding), metav1.UpdateOptions{})
	case kinds.VolumeAttachment:
		return clientset.StorageV1().VolumeAttachments().Update(ctx, resource.(*storagev1.VolumeAttachment), metav1.UpdateOptions{})
	case kinds.PriorityClass:
		return clientset.SchedulingV1().PriorityClasses().Update(ctx, resource.(*schedulingv1.PriorityClass), metav1.UpdateOptions{})
	}
	return nil, fmt.Errorf("resource type '%s' is not supported", kind.DisplayName())
}

func getResource(ctx context.Context, clientset kubernetes.Interface, namespace string, kind kinds.Kind, resourceName string) (interface{}, error) {
	switch kind {
	case kinds.ConfigMap:
		return clientset.CoreV1().ConfigMaps(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case kinds.Secret:
		return clientset.CoreV1().Secrets(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case kinds.Service:
		return clientset.CoreV1().Services(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case kinds.Deployment:
		return clientset.AppsV1().Deployments(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case kinds.HorizontalPodAutoscaler:
		return clientset.AutoscalingV2().HorizontalPodAutoscalers(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case kinds.Ingress:
		return clientset.NetworkingV1().Ingresses(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case kinds.PodDisruptionBudget:
		return clientset.PolicyV1().PodDisruptionBudgets(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case kinds.Role:
		return clientset.RbacV1().Roles(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case kinds.ClusterRole:
		return clientset.RbacV1().ClusterRoles().Get(ctx, resourceName, metav1.GetOptions{})
	case kinds.ClusterRoleBinding:
		return clientset.RbacV1().ClusterRoleBindings().Get(ctx, resourceName, metav1.GetOptions{})
	case kinds.PersistentVolumeClaim:
		return clientset.CoreV1().PersistentVolumeClaims(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case kinds.StatefulSet:
		return clientset.AppsV1().StatefulSets(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case kinds.ServiceAccount:
		return clientset.CoreV1().ServiceAccounts(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case kinds.PersistentVolume:
		return clientset.CoreV1().PersistentVolumes().Get(ctx, resourceName, metav1.GetOptions{})
	case kinds.Pod:
		return clientset.CoreV1().Pods(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case kinds.Job:
		return clientset.BatchV1().Jobs(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case kinds.ReplicaSet:
		return clientset.AppsV1().ReplicaSets(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case kinds.DaemonSet:
		return clientset.AppsV1().DaemonSets(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case kinds.StorageClass:
		return clientset.StorageV1().StorageClasses().Get(ctx, resourceName, metav1.GetOptions{})
	case kinds.NetworkPolicy:
		return clientset.NetworkingV1().NetworkPolicies(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case kinds.RoleBinding:
		return clientset.RbacV1().RoleBindings(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	case kinds.VolumeAttachment:
		return clientset.StorageV1().VolumeAttachments().Get(ctx, resourceName, metav1.GetOptions{})
	case kinds.PriorityClass:
		return clientset.SchedulingV1().PriorityClasses().Get(ctx, resourceName, metav1.GetOptions{})
	}
	return nil, fmt.Errorf("resource type '%s' is not supported", kind.DisplayName())
}

func DeleteResource(ctx context.Context, diff []ResourceInfo, clientset kubernetes.Interface, namespace string, kind kinds.Kind, noInteractive bool) ([]ResourceInfo, error) {
	deletedDiff := []ResourceInfo{}
	displayName := kind.DisplayName()

	for i, resource := range diff {
		deleteFunc, exists := DeleteResourceCmd(ctx)[kind]
		if !exists {
			fmt.Printf("Resource type '%s' is not supported\n", resource.Name)
			continue
		}

		// Deleting an object that is already terminating does nothing, so objects
		// stuck on finalizers get their finalizers cleared instead. The reason is
		// only a hint (a Job condition message can carry the same text), so the
		// live object decides. Only a successful read that shows the object is not
		// stuck falls back to the ordinary delete.
		var stuckObj metav1.Object
		if resource.Reason == pendingDeletionReason {
			object, err := getResource(ctx, clientset, namespace, kind, resource.Name)
			switch {
			case apierrors.IsNotFound(err):
				fmt.Printf("%s %s in namespace %s is already gone\n", displayName, resource.Name, namespace)
				continue
			case err != nil:
				fmt.Fprintf(os.Stderr, "Failed to read %s %s in namespace %s: %v\n", displayName, resource.Name, namespace, err)
				deletedDiff = append(deletedDiff, resource)
				continue
			}
			if obj := object.(metav1.Object); CheckFinalizers(obj.GetFinalizers(), obj.GetDeletionTimestamp()) {
				stuckObj = obj
			}
		}
		pendingDeletion := stuckObj != nil

		if !noInteractive {
			// Interrupted: ask nothing more, leave the remaining entries as reported.
			if err := ctx.Err(); err != nil {
				return append(deletedDiff, diff[i:]...), err
			}
			if pendingDeletion {
				fmt.Printf("Do you want to remove the finalizers of %s %s in namespace %s so its pending deletion can complete? (Y/N): ", displayName, resource.Name, namespace)
			} else {
				fmt.Printf("Do you want to delete %s %s in namespace %s? (Y/N): ", displayName, resource.Name, namespace)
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
				fmt.Printf("Do you want flag the resource %s %s in namespace %s as In Use? (Y/N): ", displayName, resource.Name, namespace)
				inUse, err := readAnswer(ctx)
				if err != nil {
					if ctx.Err() != nil {
						return append(deletedDiff, diff[i+1:]...), ctx.Err()
					}
					fmt.Fprintf(os.Stderr, "Failed to read input: %v\n", err)
					continue
				}

				if strings.ToLower(inUse) == "y" || strings.ToLower(inUse) == "yes" {
					if err := FlagResource(ctx, clientset, namespace, kind, resource.Name); err != nil {
						fmt.Fprintf(os.Stderr, "Failed to flag resource %s %s in namespace %s as In Use: %v\n", displayName, resource.Name, namespace, err)
					}
					continue
				}
				continue
			}
		}

		if pendingDeletion {
			fmt.Printf("Removing finalizers of %s %s in namespace %s\n", displayName, resource.Name, namespace)
			// The object still carries the resourceVersion it was read with, so the
			// API server rejects the update if it changed or was replaced since.
			stuckObj.SetFinalizers(nil)
			if _, err := updateResource(ctx, clientset, namespace, kind, stuckObj); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to remove finalizers of %s %s in namespace %s: %v\n", displayName, resource.Name, namespace, err)
				// An object that is gone needs no entry, anything else stays visible as reported.
				if !apierrors.IsNotFound(err) {
					deletedDiff = append(deletedDiff, resource)
				}
				continue
			}
		} else {
			fmt.Printf("Deleting %s %s in namespace %s\n", displayName, resource.Name, namespace)
			if err := deleteFunc(clientset, namespace, resource.Name); err != nil {
				fmt.Fprintf(os.Stderr, "Failed to delete %s %s in namespace %s: %v\n", displayName, resource.Name, namespace, err)
				continue
			}
		}
		deletedResource := resource
		deletedResource.Name += "-DELETED"
		deletedDiff = append(deletedDiff, deletedResource)
	}

	return deletedDiff, nil
}

func DeleteDynamicResource(ctx context.Context, diff []ResourceInfo, dynamicClient dynamic.Interface, namespace string, gvr schema.GroupVersionResource, noInteractive bool) ([]ResourceInfo, error) {
	deletedDiff := []ResourceInfo{}

	for i, resource := range diff {
		if !noInteractive {
			if err := ctx.Err(); err != nil {
				return append(deletedDiff, diff[i:]...), err
			}
			fmt.Printf("Do you want to delete %s %s in namespace %s? (Y/N): ", gvr.Resource, resource.Name, namespace)
			confirmation, err := readAnswer(ctx)
			if err != nil {
				if ctx.Err() != nil {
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
				fmt.Printf("Do you want flag the resource %s %s in namespace %s as In Use? (Y/N): ", gvr.Resource, resource.Name, namespace)
				inUse, err := readAnswer(ctx)
				if err != nil {
					if ctx.Err() != nil {
						return append(deletedDiff, diff[i+1:]...), ctx.Err()
					}
					fmt.Fprintf(os.Stderr, "Failed to read input: %v\n", err)
					continue
				}

				if strings.ToLower(inUse) == "y" || strings.ToLower(inUse) == "yes" {
					if err := FlagDynamicResource(ctx, dynamicClient, namespace, gvr, resource.Name); err != nil {
						fmt.Fprintf(os.Stderr, "Failed to flag resource %s %s in namespace %s as In Use: %v\n", gvr.Resource, resource.Name, namespace, err)
					}
					continue
				}
				continue
			}
		}

		fmt.Printf("Deleting %s %s in namespace %s\n", gvr.Resource, resource.Name, namespace)
		if err := dynamicClient.Resource(gvr).Namespace(namespace).Delete(ctx, resource.Name, metav1.DeleteOptions{}); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to delete %s %s in namespace %s: %v\n", gvr.Resource, resource.Name, namespace, err)
			continue
		}
		deletedResource := resource
		deletedResource.Name += "-DELETED"
		deletedDiff = append(deletedDiff, deletedResource)
	}

	return deletedDiff, nil
}

func FlagDynamicResource(ctx context.Context, dynamicClient dynamic.Interface, namespace string, gvr schema.GroupVersionResource, resourceName string) error {
	resource, err := dynamicClient.Resource(gvr).Namespace(namespace).Get(ctx, resourceName, metav1.GetOptions{})
	if err != nil {
		return err
	}
	labels := resource.GetLabels()
	if labels == nil {
		labels = make(map[string]string)
	}
	labels["kor/used"] = "true"
	resource.SetLabels(labels)
	_, err = dynamicClient.Resource(gvr).Namespace(namespace).Update(ctx, resource, metav1.UpdateOptions{})
	return err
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
