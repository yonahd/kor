// Package kinds is the single place that defines the names of the Kubernetes
// resources kor deals with. Use it instead of writing a name as a string. See
// "Resource Naming Convention" in CONTRIBUTING.md.
package kinds

import (
	"slices"
	"strings"
)

// Kind is the kind of a resource as the Kubernetes API writes it, such as
// "ConfigMap". All other forms of the name are derived from it.
type Kind string

// The kinds kor finds unused resources of.
const (
	ClusterRole              Kind = "ClusterRole"
	ClusterRoleBinding       Kind = "ClusterRoleBinding"
	ConfigMap                Kind = "ConfigMap"
	CustomResourceDefinition Kind = "CustomResourceDefinition"
	DaemonSet                Kind = "DaemonSet"
	Deployment               Kind = "Deployment"
	HorizontalPodAutoscaler  Kind = "HorizontalPodAutoscaler"
	Ingress                  Kind = "Ingress"
	Job                      Kind = "Job"
	NetworkPolicy            Kind = "NetworkPolicy"
	Node                     Kind = "Node"
	PersistentVolume         Kind = "PersistentVolume"
	PersistentVolumeClaim    Kind = "PersistentVolumeClaim"
	Pod                      Kind = "Pod"
	PodDisruptionBudget      Kind = "PodDisruptionBudget"
	PriorityClass            Kind = "PriorityClass"
	ReplicaSet               Kind = "ReplicaSet"
	Role                     Kind = "Role"
	RoleBinding              Kind = "RoleBinding"
	Secret                   Kind = "Secret"
	Service                  Kind = "Service"
	ServiceAccount           Kind = "ServiceAccount"
	StatefulSet              Kind = "StatefulSet"
	StorageClass             Kind = "StorageClass"
	VerticalPodAutoscaler    Kind = "VerticalPodAutoscaler"
	VolumeAttachment         Kind = "VolumeAttachment"
)

// Kinds that kor only reads or mentions.
const (
	CronJob        Kind = "CronJob"
	EndpointSlice  Kind = "EndpointSlice"
	ServiceMonitor Kind = "ServiceMonitor"
)

// names holds what cannot be derived from the kind.
type names struct {
	// abbreviation replaces the kind in text for people.
	abbreviation string
	// result is the name in the output of kor, if it is not the kind. Users depend
	// on these names, so they stay as they are. Do not set it for new kinds.
	result string
	// shortNames are the aliases of the command, next to the plural.
	shortNames []string
}

var all = map[Kind]names{
	ClusterRole:              {},
	ClusterRoleBinding:       {},
	ConfigMap:                {shortNames: []string{"cm"}},
	CronJob:                  {},
	CustomResourceDefinition: {abbreviation: "CRD", result: "Crd", shortNames: []string{"crd", "crds"}},
	DaemonSet:                {shortNames: []string{"ds"}},
	Deployment:               {shortNames: []string{"deploy"}},
	EndpointSlice:            {},
	HorizontalPodAutoscaler:  {abbreviation: "HPA", result: "Hpa", shortNames: []string{"hpa"}},
	Ingress:                  {shortNames: []string{"ing"}},
	Job:                      {},
	NetworkPolicy:            {shortNames: []string{"netpol"}},
	Node:                     {},
	PersistentVolume:         {abbreviation: "PV", result: "Pv", shortNames: []string{"pv"}},
	PersistentVolumeClaim:    {abbreviation: "PVC", result: "Pvc", shortNames: []string{"pvc"}},
	Pod:                      {shortNames: []string{"po"}},
	PodDisruptionBudget:      {abbreviation: "PDB", result: "Pdb", shortNames: []string{"pdb"}},
	PriorityClass:            {shortNames: []string{"pc"}},
	ReplicaSet:               {shortNames: []string{"rs"}},
	Role:                     {},
	RoleBinding:              {},
	Secret:                   {},
	Service:                  {shortNames: []string{"svc"}},
	ServiceAccount:           {shortNames: []string{"sa"}},
	ServiceMonitor:           {},
	StatefulSet:              {shortNames: []string{"sts"}},
	StorageClass:             {shortNames: []string{"sc"}},
	VerticalPodAutoscaler:    {abbreviation: "VPA", result: "Vpa", shortNames: []string{"vpa"}},
	VolumeAttachment:         {},
}

// All returns the defined kinds in alphabetical order.
func All() []Kind {
	kinds := make([]Kind, 0, len(all))
	for kind := range all {
		kinds = append(kinds, kind)
	}
	slices.Sort(kinds)
	return kinds
}

// Plural returns the plural of the kind, such as "NetworkPolicies".
func (k Kind) Plural() string {
	return Plural(string(k))
}

// Abbreviation returns the abbreviation used in text, such as "PVC", or "" if the
// kind is always written in full.
func (k Kind) Abbreviation() string {
	return all[k].abbreviation
}

// DisplayName returns the name to use in text for people: "PVC" or "ConfigMap".
func (k Kind) DisplayName() string {
	if abbreviation := k.Abbreviation(); abbreviation != "" {
		return abbreviation
	}
	return string(k)
}

// DisplayPlural returns the plural of DisplayName: "PVCs" or "ConfigMaps".
func (k Kind) DisplayPlural() string {
	return Plural(k.DisplayName())
}

// ResultName returns the name in the results, which is a key of the JSON and YAML
// output and the kind label of the metrics: "Pvc" or "ConfigMap".
func (k Kind) ResultName() string {
	if result := all[k].result; result != "" {
		return result
	}
	return string(k)
}

// CommandName returns the name of the command, which is also the singular name in
// the Kubernetes API: "persistentvolumeclaim".
func (k Kind) CommandName() string {
	return strings.ToLower(string(k))
}

// CommandAliases returns the other names of the command: "pvc" and
// "persistentvolumeclaims".
func (k Kind) CommandAliases() []string {
	return append(slices.Clone(all[k].shortNames), strings.ToLower(k.Plural()))
}

// FromCommandName returns the kind with the given CommandName.
func FromCommandName(name string) (Kind, bool) {
	return find(func(k Kind) bool { return k.CommandName() == name })
}

// FromResultName returns the kind with the given ResultName.
func FromResultName(name string) (Kind, bool) {
	return find(func(k Kind) bool { return k.ResultName() == name })
}

func find(matches func(Kind) bool) (Kind, bool) {
	for kind := range all {
		if matches(kind) {
			return kind, true
		}
	}
	return "", false
}

// Plural returns the plural of a kind or an abbreviation.
func Plural(name string) string {
	if stem, found := strings.CutSuffix(name, "y"); found && !endsInVowel(stem) {
		return stem + "ies"
	}
	if strings.HasSuffix(name, "s") {
		return name + "es"
	}
	return name + "s"
}

func endsInVowel(s string) bool {
	return s != "" && strings.ContainsAny(s[len(s)-1:], "aeiou")
}
