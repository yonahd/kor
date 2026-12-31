// Package naming checks that the code and docs follow the resource naming
// convention described in CONTRIBUTING.md ("Resource Naming Convention").
package naming

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const repoRoot = "../.."

// kinds are the names whose casing is checked everywhere. Kinds that are also
// everyday words (Service, Job, Node, Role, ...) cannot be checked reliably, so
// they are left to the review.
var kinds = []string{
	"ClusterRole",
	"ClusterRoleBinding",
	"ConfigMap",
	"CronJob",
	"CustomResourceDefinition",
	"DaemonSet",
	"EndpointSlice",
	"HorizontalPodAutoscaler",
	"NetworkPolicy",
	"PersistentVolume",
	"PersistentVolumeClaim",
	"Pod",
	"PodDisruptionBudget",
	"PriorityClass",
	"ReplicaSet",
	"RoleBinding",
	"ServiceAccount",
	"ServiceMonitor",
	"StatefulSet",
	"StorageClass",
	"VolumeAttachment",
}

// abbreviations are the only short forms allowed in names and prose.
var abbreviations = []string{"CRD", "HPA", "PDB", "PV", "PVC"}

// resultTypes are the type names in the output of kor (JSON and YAML keys, and the
// kind label of the metrics) that predate the convention. Users depend on them.
var resultTypes = []string{"Crd", "Hpa", "Pdb", "Pv", "Pvc"}

// commandKinds are the kinds that are only checked in the command descriptions.
var commandKinds = []string{"Deployment", "Ingress", "Job", "Node", "Role", "Secret", "Service"}

var (
	// canonical maps the lowercase singular and plural of each name to its casing.
	canonical = canonicalNames(slices.Concat(kinds, abbreviations))
	// proseNames matches the names in any casing, also when written as separate words.
	proseNames = regexp.MustCompile(`(?i)\b(?:` + alternatives(slices.Concat(kinds, abbreviations), " ?") + `)\b`)
	// identifierKinds matches the multi-word kinds inside an identifier, in any casing.
	// Go matches the alternatives in order, so the longest come first.
	identifierKinds = regexp.MustCompile(`(?i)` + alternatives(multiWord(kinds), ""))

	allowedAbbreviation   = regexp.MustCompile(`CRD|HPA|PDB|PVC?`)
	mixedCaseAbbreviation = regexp.MustCompile(`(?:^|[^I])(?:Crd|Hpa|Pdb|Pvc?)s?(?:[^a-z]|$)`)
	otherAbbreviation     = regexp.MustCompile(`(?:^|[a-z0-9])(?:CM|CR|CRB|DS|RB|SA|STS|SVC)s?(?:[A-Z][a-z]|[^A-Za-z]|$)`)
	otherAbbreviationWord = regexp.MustCompile(`\b(?:CM|CRB|DS|RB|SA|STS|SVC)s?\b`)

	commandDescription = regexp.MustCompile(`^Gets unused (.+)$`)
	letters            = regexp.MustCompile(`[A-Za-z]+`)
	// literals are the parts of prose that quote code, values or links.
	literals = regexp.MustCompile("`[^`]*`" + `|"[^"\s]*"|https?://\S+|\]\([^)]*\)|<[^>]*>`)
)

func plural(name string) string {
	switch {
	case strings.HasSuffix(name, "y"):
		return strings.TrimSuffix(name, "y") + "ies"
	case strings.HasSuffix(name, "s"):
		return name + "es"
	default:
		return name + "s"
	}
}

func canonicalNames(names []string) map[string]string {
	result := make(map[string]string, 2*len(names))
	for _, name := range names {
		result[strings.ToLower(name)] = name
		result[strings.ToLower(plural(name))] = plural(name)
	}
	return result
}

func multiWord(names []string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool {
		return len(camelCaseWords(name)) == 1
	})
}

func camelCaseWords(name string) []string {
	return regexp.MustCompile(`[A-Z][a-z]+|[A-Z]+s?`).FindAllString(name, -1)
}

// alternatives returns a pattern for the singular and plural of the names, longest
// first, with separator between their words.
func alternatives(names []string, separator string) string {
	var patterns []string
	for _, name := range names {
		for _, form := range []string{name, plural(name)} {
			patterns = append(patterns, strings.Join(camelCaseWords(form), separator))
		}
	}
	slices.SortFunc(patterns, func(a, b string) int { return len(b) - len(a) })
	return strings.Join(patterns, "|")
}

// checkIdentifier checks a Go identifier: kinds in PascalCase, or camelCase at the
// start, and no abbreviations other than the allowed ones in upper case.
func checkIdentifier(name string) []string {
	var problems []string
	for _, loc := range identifierKinds.FindAllStringIndex(name, -1) {
		got := name[loc[0]:loc[1]]
		want := canonical[strings.ToLower(got)]
		// In ServiceAccountSubjects the S is not a plural.
		if strings.HasSuffix(got, "S") {
			got, want = strings.TrimSuffix(got, "S"), strings.TrimSuffix(want, "s")
		}
		if got == want || (loc[0] == 0 && got == strings.ToLower(want[:1])+want[1:]) {
			continue
		}
		problems = append(problems, fmt.Sprintf("identifier %s: write %s, or %s at the start of an unexported name",
			name, want, strings.ToLower(want[:1])+want[1:]))
	}
	if mixedCaseAbbreviation.MatchString(name) {
		problems = append(problems, fmt.Sprintf("identifier %s: write abbreviations in upper case (%s)", name, strings.Join(abbreviations, ", ")))
	}
	if otherAbbreviation.MatchString(allowedAbbreviation.ReplaceAllString(name, "_")) {
		problems = append(problems, fmt.Sprintf("identifier %s: write the kind in full instead of abbreviating it", name))
	}
	return problems
}

// checkProse checks text for people: comments, docs, messages and help.
func checkProse(text string) []string {
	text = literals.ReplaceAllString(text, " ` ")
	var problems []string
	for _, loc := range proseNames.FindAllStringIndex(text, -1) {
		if partOfLiteral(text[:loc[0]], text[loc[1]:]) {
			continue
		}
		got := text[loc[0]:loc[1]]
		if want := canonical[strings.ToLower(strings.ReplaceAll(got, " ", ""))]; got != want {
			problems = append(problems, fmt.Sprintf("%q: write %s", got, want))
		}
	}
	for _, loc := range otherAbbreviationWord.FindAllStringIndex(text, -1) {
		if !partOfLiteral(text[:loc[0]], text[loc[1]:]) {
			problems = append(problems, fmt.Sprintf("%q: write the kind in full", text[loc[0]:loc[1]]))
		}
	}
	return problems
}

// partOfLiteral reports whether the text around a word makes it part of a value,
// such as the name "configmap-1", the flag "--pvc=x" or the list "cm,configmaps".
func partOfLiteral(before, after string) bool {
	const joining = "-_/=\\"
	if before != "" && strings.ContainsAny(before[len(before)-1:], joining+".,:") {
		return true
	}
	if after == "" {
		return false
	}
	return strings.ContainsAny(after[:1], joining) ||
		(strings.ContainsAny(after[:1], ".,:") && len(after) > 1 && !strings.ContainsAny(after[1:2], " \t\n\\*)"))
}

// checkString checks a string literal. Strings with spaces are prose. In others,
// which are values, a kind is either all lowercase or in PascalCase.
func checkString(value string) []string {
	if slices.Contains(resultTypes, value) {
		return nil
	}
	if match := commandDescription.FindStringSubmatch(value); match != nil && match[1] != "resources" {
		if want, ok := canonicalNames(slices.Concat(kinds, abbreviations, commandKinds))[strings.ToLower(match[1])]; !ok || match[1] != want {
			return []string{fmt.Sprintf("%q: end the description with the plural of the kind", value)}
		}
	}
	if strings.ContainsAny(value, " \n") {
		return checkProse(value)
	}
	var problems []string
	for _, word := range letters.FindAllString(value, -1) {
		if want, ok := canonical[strings.ToLower(word)]; ok && word != want && word != strings.ToLower(word) {
			problems = append(problems, fmt.Sprintf("%q: write %s or %s", value, want, strings.ToLower(want)))
		}
	}
	return problems
}

func checkGo(path string, source []byte) ([]string, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, path, source, parser.ParseComments)
	if err != nil {
		return nil, err
	}

	var problems []string
	report := func(pos token.Pos, found []string) {
		for _, problem := range found {
			problems = append(problems, fmt.Sprintf("%s:%d: %s", path, files.Position(pos).Line, problem))
		}
	}

	selected := make(map[*ast.Ident]bool)
	ast.Inspect(file, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.SelectorExpr:
			// Checked where it is declared, which may be in another module.
			selected[node.Sel] = true
		case *ast.Ident:
			if !selected[node] {
				report(node.Pos(), checkIdentifier(node.Name))
			}
		case *ast.BasicLit:
			if node.Kind == token.STRING {
				if value, err := strconv.Unquote(node.Value); err == nil {
					report(node.Pos(), checkString(value))
				}
			}
		}
		return true
	})
	for _, group := range file.Comments {
		for _, comment := range group.List {
			if !strings.HasPrefix(comment.Text, "//go:") {
				report(comment.Pos(), checkProse(comment.Text))
			}
		}
	}
	return problems, nil
}

func checkLines(path string, source []byte, prose func(line string) string) []string {
	var problems []string
	for i, line := range strings.Split(string(source), "\n") {
		for _, problem := range checkProse(prose(line)) {
			problems = append(problems, fmt.Sprintf("%s:%d: %s", path, i+1, problem))
		}
	}
	return problems
}

func checkMarkdown(path string, source []byte) []string {
	inCode := false
	return checkLines(path, source, func(line string) string {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inCode = !inCode
			return ""
		}
		if inCode {
			return ""
		}
		return line
	})
}

// checkHashComments checks the comments of files such as YAML and shell scripts.
func checkHashComments(path string, source []byte) []string {
	comment := regexp.MustCompile(`(?:^|\s)#(.*)$`)
	return checkLines(path, source, func(line string) string {
		if match := comment.FindStringSubmatch(line); match != nil {
			return match[1]
		}
		return ""
	})
}

func checkTemplateComments(path string, source []byte) []string {
	inComment := false
	return checkLines(path, source, func(line string) string {
		starts, ends := strings.Contains(line, "{{/*"), strings.Contains(line, "*/}}")
		prose := inComment || starts
		inComment = (inComment || starts) && !ends
		if prose {
			return line
		}
		return ""
	})
}

func checkFile(path string, source []byte) ([]string, error) {
	switch filepath.Ext(path) {
	case ".go":
		return checkGo(path, source)
	case ".md":
		return checkMarkdown(path, source), nil
	case ".yaml", ".yml", ".sh":
		return checkHashComments(path, source), nil
	case ".tpl":
		return checkTemplateComments(path, source), nil
	}
	return nil, nil
}

func TestResourceNaming(t *testing.T) {
	err := filepath.WalkDir(repoRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := entry.Name()
		if entry.IsDir() {
			hidden := strings.HasPrefix(name, ".") && path != repoRoot && name != ".github"
			// The examples of wrong names in this directory are not mistakes.
			if hidden || name == "build" || name == "dist" || name == "naming" {
				return filepath.SkipDir
			}
			return nil
		}

		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(repoRoot, path)
		if err != nil {
			return err
		}
		problems, err := checkFile(relative, source)
		for _, problem := range problems {
			t.Error(problem)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if t.Failed() {
		t.Log(`See "Resource Naming Convention" in CONTRIBUTING.md`)
	}
}

func TestCheckIdentifier(t *testing.T) {
	for name, valid := range map[string]bool{
		"GetUnusedConfigMaps":          true,
		"configMaps":                   true,
		"serviceAccountSubjects":       true,
		"persistentVolumeSecretsOnce":  true,
		"processNamespaceDaemonSets":   true,
		"GetUnusedPVCs":                true,
		"unusedCRDs":                   true,
		"NewPVCmd":                     true,
		"pvcNames":                     true,
		"cm":                           true,
		"AddressTypeIPv4":              true,
		"isCSIDriver":                  true,
		"GetUnusedConfigmaps":          false,
		"configmap":                    false,
		"daemonsetsConfig":             false,
		"createNetworkpolicies":        false,
		"GetUnusedPvcs":                false,
		"processCrds":                  false,
		"processNamespaceSA":           false,
		"getUnusedCMs":                 false,
		"TestProcessCMWithoutConsumer": false,
	} {
		if problems := checkIdentifier(name); (len(problems) == 0) != valid {
			t.Errorf("%s: expected valid=%v, got %q", name, valid, problems)
		}
	}
}

func TestCheckProse(t *testing.T) {
	for text, valid := range map[string]bool{
		"Lists the ConfigMaps used by a Pod, StatefulSet or PVC.": true,
		"Expected configmap-1 in output":                          true,
		"Run `kor configmap` or \"cm,configmaps\"":                true,
		"See pkg/kor/configmaps.go and https://x.io/pods":         true,
		"See [the docs](https://x.io/daemonset)":                  true,
		"The namespace has no ingress rule":                       true,
		"Lists the configmaps.":                                   false,
		"Lists the Daemonsets":                                    false,
		"Lists the daemonSets":                                    false,
		"Lists the cluster role bindings":                         false,
		"Lists the network policies":                              false,
		"unused pvcs":                                             false,
		"Pdb has no selector":                                     false,
		"The SA does not exist":                                   false,
	} {
		if problems := checkProse(text); (len(problems) == 0) != valid {
			t.Errorf("%q: expected valid=%v, got %q", text, valid, problems)
		}
	}
}

func TestCheckString(t *testing.T) {
	for value, valid := range map[string]bool{
		"Pvc":                       true,
		"DaemonSet":                 true,
		"daemonsets":                true,
		"test-clusterrole1":         true,
		"cm,configmaps":             true,
		"Gets unused Services":      true,
		"Gets unused resources":     true,
		"ConfigMap is not in use":   true,
		"daemonSets":                false,
		"test-clusterRole1":         false,
		"Gets unused services":      false,
		"Gets unused role bindings": false,
		"failed to list pods: %w":   false,
	} {
		if problems := checkString(value); (len(problems) == 0) != valid {
			t.Errorf("%q: expected valid=%v, got %q", value, valid, problems)
		}
	}
}

func TestCheckFile(t *testing.T) {
	cases := []struct {
		path     string
		source   string
		problems int
	}{
		{"a.go", "package a\n\n// Finds configmaps.\nvar configmap = \"daemon set\"\n", 3},
		{"a.go", "package a\n\n//go:embed exceptions/configmaps/configmaps.json\nvar configMap = b.GetConfigmap\n", 0},
		{"a.md", "Daemonset\n```sh\nkor daemonset x\n```\npods\n", 2},
		{"a.yaml", "configmap: x # the configmap\n", 1},
		{"a.tpl", "{{/*\nthe service account\n*/}}\nservice account\n", 1},
	}
	for _, c := range cases {
		problems, err := checkFile(c.path, []byte(c.source))
		if err != nil {
			t.Fatal(err)
		}
		if len(problems) != c.problems {
			t.Errorf("%s %q: expected %d problems, got %q", c.path, c.source, c.problems, problems)
		}
	}
}
