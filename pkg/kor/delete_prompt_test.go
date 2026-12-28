package kor

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/yonahd/kor/pkg/common"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/testutils"
)

var promptPattern = regexp.MustCompile(`Do you want (to delete|flag the resource) (\S+) (\S+) in namespace (\S+?)(?: as In Use)?\? \(Y/N\): `)

// prompt is one question kor asked.
type prompt struct {
	flag     bool   // the "flag as In Use" follow-up, not the delete question
	resource string // "<namespace>/<kind>/<name>"
}

// runWithTerminal runs fn with stdin and stdout attached to a simulated user,
// who answers a prompt only after the output has been quiet for a while. A
// second prompt opened in the meantime is reported as an overlap. It returns
// the prompts in the order they were asked.
func runWithTerminal(t *testing.T, answer func(prompt) string, fn func()) []prompt {
	t.Helper()
	inReader, inWriter, err := os.Pipe()
	if err != nil {
		t.Fatalf("Error creating stdin pipe: %v", err)
	}
	outReader, outWriter, err := os.Pipe()
	if err != nil {
		t.Fatalf("Error creating stdout pipe: %v", err)
	}
	originalIn, originalOut := os.Stdin, os.Stdout
	os.Stdin, os.Stdout = inReader, outWriter
	defer func() {
		os.Stdin, os.Stdout = originalIn, originalOut
		_ = inReader.Close()
		_ = inWriter.Close()
		_ = outReader.Close()
	}()

	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() { _ = outWriter.Close() }()
		fn()
	}()

	chunks := make(chan string)
	go func() {
		defer close(chunks)
		buf := make([]byte, 4096)
		for {
			n, err := outReader.Read(buf)
			if n > 0 {
				chunks <- string(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()

	const quiet = 100 * time.Millisecond
	deadline := time.After(30 * time.Second)
	var prompts []prompt
	var pending string
	for {
		select {
		case chunk, open := <-chunks:
			if !open {
				<-done
				return prompts
			}
			pending += chunk
			continue
		case <-time.After(quiet):
		case <-deadline:
			// Unblocks reads of stdin, so fn is not left running.
			_ = inWriter.Close()
			t.Fatalf("Timed out, output since the last answer: %q", pending)
		}

		matches := promptPattern.FindAllStringSubmatch(pending, -1)
		if len(matches) == 0 {
			continue
		}
		if len(matches) > 1 {
			t.Errorf("Expected one open prompt at a time, got %d: %q", len(matches), pending)
		}
		pending = ""
		for _, m := range matches {
			p := prompt{flag: m[1] != "to delete", resource: strings.Join([]string{m[4], m[2], m[3]}, "/")}
			prompts = append(prompts, p)
			if _, err := inWriter.WriteString(answer(p) + "\n"); err != nil {
				t.Errorf("Error answering %v: %v", p, err)
			}
		}
	}
}

func createTwoNamespacesWithUnusedResources() *fake.Clientset {
	return fake.NewClientset(
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "ns1"}},
		&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "ns2"}},
		testutils.CreateTestConfigmap("ns1", "cm-1", testutils.AppLabels),
		testutils.CreateTestConfigmap("ns2", "cm-2", testutils.AppLabels),
		testutils.CreateTestSecret("ns1", "secret-1", testutils.AppLabels),
		testutils.CreateTestSecret("ns2", "secret-2", testutils.AppLabels),
	)
}

func TestGetUnusedAllNamespacedInteractiveDeletePromptsOneAtATime(t *testing.T) {
	clientset := createTwoNamespacesWithUnusedResources()

	deleted := map[string]bool{"ns1/ConfigMap/cm-1": true, "ns2/Secret/secret-2": true}
	flagged := map[string]bool{"ns2/ConfigMap/cm-2": true}
	yesNo := map[bool]string{true: "y", false: "n"}

	var output string
	var runErr error
	prompts := runWithTerminal(t, func(p prompt) string {
		if p.flag {
			return yesNo[flagged[p.resource]]
		}
		return yesNo[deleted[p.resource]]
	}, func() {
		output, runErr = GetUnusedAllNamespaced(&filters.Options{}, clientset, testutils.CreateTestServiceMonitorClient(), "json", common.Opts{GroupBy: "namespace", DeleteFlag: true})
	})
	if runErr != nil {
		t.Fatalf("Error calling GetUnusedAllNamespaced: %v", runErr)
	}

	// Four delete questions, two of them declined and followed up.
	if len(prompts) != 6 {
		t.Errorf("Expected 6 prompts, got %v", prompts)
	}
	for i, p := range prompts {
		if p.flag && (i == 0 || prompts[i-1] != (prompt{resource: p.resource})) {
			t.Errorf("Expected the follow-up for %s right after its delete prompt, got %v", p.resource, prompts)
		}
	}

	var actual map[string]map[string][]string
	if err := json.Unmarshal([]byte(output), &actual); err != nil {
		t.Fatalf("Error unmarshaling output: %v", err)
	}
	for _, resource := range []string{"ns1/ConfigMap/cm-1", "ns2/ConfigMap/cm-2", "ns1/Secret/secret-1", "ns2/Secret/secret-2"} {
		parts := strings.Split(resource, "/")
		namespace, kind, name := parts[0], parts[1], parts[2]

		var object metav1.Object
		var err error
		if kind == "ConfigMap" {
			object, err = clientset.CoreV1().ConfigMaps(namespace).Get(context.Background(), name, metav1.GetOptions{})
		} else {
			object, err = clientset.CoreV1().Secrets(namespace).Get(context.Background(), name, metav1.GetOptions{})
		}
		if deleted[resource] {
			if !apierrors.IsNotFound(err) {
				t.Errorf("Expected %s to be deleted, got error %v", resource, err)
			}
			name += "-DELETED"
		} else if err != nil {
			t.Errorf("Expected %s to be kept, got error %v", resource, err)
		} else if got := object.GetLabels()["kor/used"] == "true"; got != flagged[resource] {
			t.Errorf("Expected %s flagged as used to be %v, got %v", resource, flagged[resource], got)
		}
		if got := actual[namespace][kind]; len(got) != 1 || got[0] != name {
			t.Errorf("Expected %s %s in %s output, got %v", kind, name, namespace, got)
		}
	}
}

func TestGetUnusedAllNamespacedInteractiveDeleteStopsPromptingWhenCancelled(t *testing.T) {
	clientset := createTwoNamespacesWithUnusedResources()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var output string
	var runErr error
	prompts := runWithTerminal(t, func(prompt) string {
		cancel() // interrupted while the first prompt is open
		return "n"
	}, func() {
		output, runErr = GetUnusedAllNamespaced(&filters.Options{Context: ctx}, clientset, testutils.CreateTestServiceMonitorClient(), "json", common.Opts{GroupBy: "namespace", DeleteFlag: true})
	})
	if runErr != nil {
		t.Fatalf("Error calling GetUnusedAllNamespaced: %v", runErr)
	}

	if len(prompts) != 1 {
		t.Errorf("Expected no prompt after cancellation, got %v", prompts)
	}
	for _, action := range clientset.Actions() {
		if verb := action.GetVerb(); verb != "list" && verb != "get" {
			t.Errorf("Expected no changes, got %s %s", verb, action.GetResource().Resource)
		}
	}
	for _, name := range []string{"cm-1", "cm-2", "secret-1", "secret-2"} {
		if !strings.Contains(output, `"`+name+`"`) {
			t.Errorf("Expected %s to be left as reported, got %s", name, output)
		}
	}
}
