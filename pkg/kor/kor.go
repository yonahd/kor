package kor

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync/atomic"

	apiextensionsclientset "k8s.io/apiextensions-api/pkg/client/clientset/clientset"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/util/homedir"
)

var ResourceKindList map[string]ResourceKind

var impersonatedUser atomic.Pointer[string]

type ExceptionResource struct {
	Namespace    string
	ResourceName string
	MatchRegex   bool
}
type IncludeExcludeLists struct {
	IncludeListStr string
	ExcludeListStr string
}
type ResourceKind struct {
	Plural     string
	ShortNames []string
}

type Config struct {
	ExceptionClusterRoles        []ExceptionResource `json:"exceptionClusterRoles"`
	ExceptionClusterRoleBindings []ExceptionResource `json:"exceptionClusterRoleBindings"`
	ExceptionConfigMaps          []ExceptionResource `json:"exceptionConfigMaps"`
	ExceptionCrds                []ExceptionResource `json:"exceptionCrds"`
	ExceptionDaemonSets          []ExceptionResource `json:"exceptionDaemonSets"`
	ExceptionDeployments         []ExceptionResource `json:"exceptionDeployments"`
	ExceptionRoles               []ExceptionResource `json:"exceptionRoles"`
	ExceptionSecrets             []ExceptionResource `json:"exceptionSecrets"`
	ExceptionServiceAccounts     []ExceptionResource `json:"exceptionServiceAccounts"`
	ExceptionServices            []ExceptionResource `json:"exceptionServices"`
	ExceptionStatefulSets        []ExceptionResource `json:"exceptionStatefulSets"`
	ExceptionStorageClasses      []ExceptionResource `json:"exceptionStorageClasses"`
	ExceptionJobs                []ExceptionResource `json:"exceptionJobs"`
	ExceptionPdbs                []ExceptionResource `json:"exceptionPdbs"`
	ExceptionRoleBindings        []ExceptionResource `json:"exceptionRoleBindings"`
	ExceptionPriorityClasses     []ExceptionResource `json:"exceptionPriorityClasses"`
	// Add other configurations if needed
}

func RemoveDuplicatesAndSort(slice []string) []string {
	uniqueSet := make(map[string]bool)
	for _, item := range slice {
		uniqueSet[item] = true
	}
	uniqueSlice := make([]string, 0, len(uniqueSet))
	for item := range uniqueSet {
		uniqueSlice = append(uniqueSlice, item)
	}
	sort.Strings(uniqueSlice)
	return uniqueSlice
}

func GetKubeConfigPath() string {
	home := homedir.HomeDir()
	return filepath.Join(home, ".kube", "config")
}

func isRunningInCluster() bool {
	_, err := os.Stat("/var/run/secrets/kubernetes.io/serviceaccount/token")
	return err == nil
}

func GetClusterName(kubeconfig string) string {
	if isRunningInCluster() {
		return ""
	}

	loader := clientcmd.NewDefaultClientConfigLoadingRules()
	loader.ExplicitPath = kubeconfig
	overrides := &clientcmd.ConfigOverrides{}
	config := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loader, overrides)
	rawConfig, err := config.RawConfig()
	if err != nil {
		return ""
	}

	contexts, ok := rawConfig.Contexts[rawConfig.CurrentContext]
	if !ok || contexts.Cluster == "" {
		return ""
	}

	return contexts.Cluster
}

// SetImpersonatedUser sets the username for subsequently created clients in this
// process. An empty user clears all impersonation settings from kubeconfig.
func SetImpersonatedUser(user string) {
	impersonatedUser.Store(&user)
}

// ResetImpersonatedUser removes the process-wide override so subsequently created
// clients preserve any impersonation settings from kubeconfig.
func ResetImpersonatedUser() {
	impersonatedUser.Store(nil)
}

func GetConfig(kubeconfig string) (*rest.Config, error) {
	config, err := loadConfig(kubeconfig)
	if err != nil {
		return nil, err
	}
	if user := impersonatedUser.Load(); user != nil {
		if *user == "" {
			config.Impersonate = rest.ImpersonationConfig{}
		} else {
			config.Impersonate.UserName = *user
		}
	}
	return config, nil
}

func loadConfig(kubeconfig string) (*rest.Config, error) {
	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()

	if kubeconfig != "" {
		loadingRules.ExplicitPath = kubeconfig
	} else {
		if isRunningInCluster() {
			return rest.InClusterConfig()
		}
	}

	configOverrides := &clientcmd.ConfigOverrides{}
	kubeConfig := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loadingRules, configOverrides)

	return kubeConfig.ClientConfig()
}

func GetKubeClient(kubeconfig string) *kubernetes.Clientset {
	config, err := GetConfig(kubeconfig)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load kubeconfig: %v\n", err)
		os.Exit(1)
	}

	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create Kubernetes client: %v\n", err)
		os.Exit(1)
	}
	return clientset
}

func GetAPIExtensionsClient(kubeconfig string) *apiextensionsclientset.Clientset {
	config, err := GetConfig(kubeconfig)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load kubeconfig: %v\n", err)
		os.Exit(1)
	}

	clientset, err := apiextensionsclientset.NewForConfig(config)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create Kubernetes client: %v\n", err)
		os.Exit(1)
	}
	return clientset
}

func GetDynamicClient(kubeconfig string) *dynamic.DynamicClient {
	config, err := GetConfig(kubeconfig)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load kubeconfig: %v\n", err)
		os.Exit(1)
	}

	clientset, err := dynamic.NewForConfig(config)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create Kubernetes client: %v\n", err)
		os.Exit(1)
	}
	return clientset
}

// TODO create formatter by resource "#", "Resource Name", "Namespace"
// TODO Functions that use this object are accompanied by repeated data acquisition operations and can be optimized.
func CalculateResourceDifference(usedResourceNames []string, allResourceNames []string) []string {
	var difference []string
	for _, name := range allResourceNames {
		found := false
		for _, usedName := range usedResourceNames {
			if name == usedName {
				found = true
				break
			}
		}
		if !found {
			difference = append(difference, name)
		}
	}
	return difference
}

func isResourceException(resourceName, namespace string, exceptions []ExceptionResource) (bool, error) {
	var match bool
	for _, e := range exceptions {
		if e.ResourceName == resourceName && e.Namespace == namespace {
			match = true
			break
		}

		if e.MatchRegex {
			namespaceRegexp, err := regexp.Compile(e.Namespace)
			if err != nil {
				return false, err
			}
			nameRegexp, err := regexp.Compile(e.ResourceName)
			if err != nil {
				return false, err
			}
			if nameRegexp.MatchString(resourceName) && namespaceRegexp.MatchString(namespace) {
				match = true
				break
			}
		}
	}
	return match, nil
}

func unmarshalConfig(data []byte) (*Config, error) {
	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, err
	}
	return &config, nil
}

func contains(slice []string, item string) bool {
	for _, element := range slice {
		if element == item {
			return true
		}
	}
	return false
}

func resourceInfoContains(slice []ResourceInfo, item string) bool {
	for _, element := range slice {
		if element.Name == item {
			return true
		}
	}
	return false
}

func GetResourceKinds(clientset kubernetes.Interface) (map[string]ResourceKind, error) {
	resourceTypes, err := clientset.Discovery().ServerPreferredResources()
	if err != nil {
		return nil, fmt.Errorf("error fetching server resources: %v", err)
	}

	kinds := make(map[string]ResourceKind)

	for _, list := range resourceTypes {
		if list == nil {
			continue // Skip nil lists (can happen if some APIs are unavailable)
		}

		for _, resource := range list.APIResources {
			singularName := resource.SingularName
			if singularName == "" {
				singularName = resource.Name
			}

			resourceKind := ResourceKind{
				Plural:     resource.Name,
				ShortNames: resource.ShortNames,
			}

			kinds[singularName] = resourceKind
		}
	}

	return kinds, nil
}

// isMissing reports whether a lookup error proves the object is gone. Only NotFound does;
// callers treat any other error (Forbidden, timeouts, ...) as the object being present.
func isMissing(err error) bool {
	return apierrors.IsNotFound(err)
}
