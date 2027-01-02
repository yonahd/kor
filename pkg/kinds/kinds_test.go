package kinds

import (
	"slices"
	"testing"
)

func TestNames(t *testing.T) {
	cases := []struct {
		kind          Kind
		plural        string
		displayName   string
		displayPlural string
		resultName    string
		commandName   string
		aliases       []string
	}{
		{ConfigMap, "ConfigMaps", "ConfigMap", "ConfigMaps", "ConfigMap", "configmap", []string{"cm", "configmaps"}},
		{Ingress, "Ingresses", "Ingress", "Ingresses", "Ingress", "ingress", []string{"ing", "ingresses"}},
		{IngressClass, "IngressClasses", "IngressClass", "IngressClasses", "IngressClass", "ingressclass", []string{"ingressclasses"}},
		{NetworkPolicy, "NetworkPolicies", "NetworkPolicy", "NetworkPolicies", "NetworkPolicy", "networkpolicy", []string{"netpol", "networkpolicies"}},
		{StorageClass, "StorageClasses", "StorageClass", "StorageClasses", "StorageClass", "storageclass", []string{"sc", "storageclasses"}},
		{Role, "Roles", "Role", "Roles", "Role", "role", []string{"roles"}},
		{PersistentVolumeClaim, "PersistentVolumeClaims", "PVC", "PVCs", "Pvc", "persistentvolumeclaim", []string{"pvc", "persistentvolumeclaims"}},
		{CustomResourceDefinition, "CustomResourceDefinitions", "CRD", "CRDs", "Crd", "customresourcedefinition", []string{"crd", "crds", "customresourcedefinitions"}},
	}

	for _, c := range cases {
		t.Run(string(c.kind), func(t *testing.T) {
			for name, values := range map[string][2]string{
				"Plural":        {c.kind.Plural(), c.plural},
				"DisplayName":   {c.kind.DisplayName(), c.displayName},
				"DisplayPlural": {c.kind.DisplayPlural(), c.displayPlural},
				"ResultName":    {c.kind.ResultName(), c.resultName},
				"CommandName":   {c.kind.CommandName(), c.commandName},
			} {
				if values[0] != values[1] {
					t.Errorf("Expected %s to be %s, got %s", name, values[1], values[0])
				}
			}
			if got := c.kind.CommandAliases(); !slices.Equal(got, c.aliases) {
				t.Errorf("Expected aliases %v, got %v", c.aliases, got)
			}
		})
	}
}

func TestPlural(t *testing.T) {
	for name, expected := range map[string]string{
		"Pod": "Pods", "NetworkPolicy": "NetworkPolicies", "Gateway": "Gateways", "IngressClass": "IngressClasses", "PVC": "PVCs",
	} {
		if got := Plural(name); got != expected {
			t.Errorf("Expected the plural of %s to be %s, got %s", name, expected, got)
		}
	}
}

// The results of kor are read by scripts and dashboards, so these names must not change.
func TestResultNamesOfAbbreviatedKindsAreStable(t *testing.T) {
	for kind, expected := range map[Kind]string{
		CustomResourceDefinition: "Crd",
		HorizontalPodAutoscaler:  "Hpa",
		PersistentVolume:         "Pv",
		PersistentVolumeClaim:    "Pvc",
		PodDisruptionBudget:      "Pdb",
	} {
		if got := kind.ResultName(); got != expected {
			t.Errorf("Expected the result name of %s to be %s, got %s", kind, expected, got)
		}
	}
}

func TestLookups(t *testing.T) {
	for _, kind := range All() {
		if got, ok := FromCommandName(kind.CommandName()); !ok || got != kind {
			t.Errorf("FromCommandName(%q) = %q, %v", kind.CommandName(), got, ok)
		}
		if got, ok := FromResultName(kind.ResultName()); !ok || got != kind {
			t.Errorf("FromResultName(%q) = %q, %v", kind.ResultName(), got, ok)
		}
	}
	if got, ok := FromCommandName("gateway"); ok {
		t.Errorf("Expected no kind for an unknown command, got %s", got)
	}
	if got, ok := FromResultName("PVC"); ok {
		t.Errorf("Expected no kind for a name that is not used in results, got %s", got)
	}
}

func TestAliasesAreUnique(t *testing.T) {
	seen := make(map[string]Kind)
	for _, kind := range All() {
		for _, name := range append(kind.CommandAliases(), kind.CommandName()) {
			if other, exists := seen[name]; exists {
				t.Errorf("%s and %s share the command name %s", other, kind, name)
			}
			seen[name] = kind
		}
	}
}
