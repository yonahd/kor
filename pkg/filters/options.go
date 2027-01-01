package filters

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/client-go/kubernetes"
)

// Options represents the flags and options for filtering unused Kubernetes resources, such as Pods, Services, or ConfigMaps.
// A resource is considered unused if it meets the following conditions:
//   - Its age (measured from the last modified time) is within the range specified by older-than and newer-than flags.
//     If older-than or newer-than is zero, no age limit is applied.
//     If both flags are set, an error is returned.
//   - Its size (measured in bytes) is within the range specified by MinSize and MaxSize flags.
//     If MinSize or MaxSize is zero, no size limit is applied.
//   - It does not have any labels that match the ExcludeLabels flag. The ExcludeLabels flag supports '=', '==', and '!=' operators,
//     and multiple label pairs can be separated by commas. For example, -l key1=value1,key2!=value2.
type Options struct {
	// Context is propagated to Kubernetes API requests.
	Context context.Context
	// OlderThan is the minimum age of the resources to be considered unused
	OlderThan string
	// NewerThan is the maximum age of the resources to be considered unused
	NewerThan string
	// ExcludeLabels is a label selector to exclude resources with matching labels
	// IncludeLabels conflicts with it, and when setting IncludeLabels, ExcludeLabels is ignored and set to empty
	ExcludeLabels []string
	// IncludeLabels is a label selector to include resources with matching labels
	IncludeLabels string
	// ExcludeNamespaces is a namespace selector to exclude resources in matching namespaces
	// IncludeNamespaces conflicts with it, and when setting IncludeNamespaces, ExcludeNamespaces is ignored and set to empty
	ExcludeNamespaces []string
	// IncludeNamespaces is a namespace selector to include resources in matching namespaces
	IncludeNamespaces []string
	// IgnoreOwnerReferences skips any resource that has ownerReferences set (for all resource types)
	IgnoreOwnerReferences bool
	// SkipNamespaceValidation skips validating namespace existence via API calls.
	// Use this in permission-limited clusters where you only have namespace-scoped RBAC (Role/RoleBinding).
	SkipNamespaceValidation bool

	namespace []string
	// nsMu guards namespace and nsLoaded.
	nsMu     sync.Mutex
	nsLoaded bool
}

func (o *Options) RequestContext() context.Context {
	if o.Context != nil {
		return o.Context
	}
	return context.Background()
}

// NewFilterOptions returns a new FilterOptions instance with default values
func NewFilterOptions() *Options {
	return &Options{
		OlderThan: "",
		NewerThan: "",
	}
}

// validateLabelSelector checks that s is a label selector in the documented
// key=value form (the '=', '==' and '!=' operators are supported). It is
// only used for --exclude-labels: --include-labels accepts any valid
// selector, so it is checked with labels.Parse alone.
func validateLabelSelector(s string) error {
	if !strings.Contains(s, "=") {
		return fmt.Errorf("invalid label format: %s", s)
	}
	if _, err := labels.Parse(s); err != nil {
		return err
	}
	return nil
}

// Validate makes sure provided values for FilterOptions are valid
func (o *Options) Validate() error {
	if o.OlderThan != "" && o.NewerThan != "" {
		return errors.New("invalid flags: older-than and newer-than cannot be used together")
	}

	// Parse and validate the labels with the same parser the filter
	// itself uses, so a selector that would fail there (and then be
	// silently ignored) is rejected up front instead.
	for _, labelStr := range o.ExcludeLabels {
		if err := validateLabelSelector(labelStr); err != nil {
			return err
		}
	}
	if o.IncludeLabels != "" {
		if _, err := labels.Parse(o.IncludeLabels); err != nil {
			return err
		}
	}

	// Parse the older-than flag value into a time.Duration value
	if o.OlderThan != "" {
		olderThan, err := time.ParseDuration(o.OlderThan)
		if err != nil {
			return err
		}
		if olderThan < 0 {
			return errors.New("OlderThan must be a non-negative duration")
		}
	}

	// Parse the newer-than flag value into a time.Duration value
	if o.NewerThan != "" {
		newerThan, err := time.ParseDuration(o.NewerThan)
		if err != nil {
			return err
		}
		if newerThan < 0 {
			return errors.New("NewerThan must be a non-negative duration")
		}
	}

	return nil
}

// Modify modifies the options
func (o *Options) Modify() {
	o.modifyLabels()
}

// ResetNamespaces drops the cached result of Namespaces, so the next call looks
// the namespaces up again.
func (o *Options) ResetNamespaces() {
	o.nsMu.Lock()
	defer o.nsMu.Unlock()
	o.namespace = nil
	o.nsLoaded = false
}

// Namespaces returns the namespaces to scan. The result is cached, except when
// the request context ended (timeout or cancellation) while resolving them, so
// a later call with a fresh context, such as the exporter's next cycle, retries.
func (o *Options) Namespaces(clientset kubernetes.Interface) []string {
	o.nsMu.Lock()
	defer o.nsMu.Unlock()
	if o.nsLoaded {
		return o.namespace
	}
	namespaces := o.resolveNamespaces(clientset)
	if o.RequestContext().Err() != nil {
		return namespaces
	}
	o.namespace = namespaces
	o.nsLoaded = true
	return namespaces
}

func (o *Options) resolveNamespaces(clientset kubernetes.Interface) []string {
	namespaces := make([]string, 0)
	namespacesMap := make(map[string]bool)
	if len(o.IncludeNamespaces) > 0 && len(o.ExcludeNamespaces) > 0 {
		fmt.Fprintf(os.Stderr, "Exclude namespaces can't be used together with include namespaces. Ignoring --exclude-namespaces (-e) flag\n")
		o.ExcludeNamespaces = nil
	}
	// Compact clears the tail of the slice it gets, and this can run more than once
	includeNamespaces := slices.Clone(o.IncludeNamespaces)
	excludeNamespaces := o.ExcludeNamespaces

	if len(o.IncludeNamespaces) > 0 {
		slices.Sort(includeNamespaces)
		includeNamespaces = slices.Compact(includeNamespaces)

		if o.SkipNamespaceValidation {
			fmt.Fprintf(os.Stderr, "Warning: skipping namespace validation for %s; nonexistent namespaces will surface as \"not found\" errors\n", strings.Join(includeNamespaces, ", "))
			for _, ns := range includeNamespaces {
				namespacesMap[ns] = true
			}
		} else {
			for _, ns := range includeNamespaces {
				_, err := clientset.CoreV1().Namespaces().Get(o.RequestContext(), ns, metav1.GetOptions{})
				switch {
				case err == nil:
					namespacesMap[ns] = true
				case apierrors.IsNotFound(err):
					fmt.Fprintf(os.Stderr, "namespace [%s] not found\n", ns)
				default:
					fmt.Fprintf(os.Stderr, "Failed to get namespace [%s]: %v\n", ns, err)
				}
			}
		}
	} else if o.SkipNamespaceValidation {
		fmt.Fprintf(os.Stderr, "--skip-namespace-validation requires --include-namespaces to be set\n")
		return nil
	} else {
		namespaceList, err := clientset.CoreV1().Namespaces().List(o.RequestContext(), metav1.ListOptions{})
		if err != nil {
			fmt.Fprintf(os.Stderr, "Failed to retrieve namespaces: %v\n", err)
			return nil
		}

		for _, ns := range namespaceList.Items {
			namespacesMap[ns.Name] = true
		}
		for _, ns := range excludeNamespaces {
			if _, exists := namespacesMap[ns]; exists {
				namespacesMap[ns] = false
			}
		}
	}
	for ns := range namespacesMap {
		if namespacesMap[ns] {
			namespaces = append(namespaces, ns)
		}
	}
	return namespaces
}

func (o *Options) modifyLabels() {
	if o.IncludeLabels != "" {
		if len(o.ExcludeLabels) > 0 {
			fmt.Fprintf(os.Stderr, "Exclude labels can't be used together with include labels. Ignoring --exclude-labels (-l) flag\n")
		}
		o.ExcludeLabels = nil
	}
}
