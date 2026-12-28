package kor

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
)

func TestShouldSkipKubeInitialization(t *testing.T) {
	cases := []struct {
		name       string
		cmdName    string
		parentName string
		expected   bool
	}{
		{name: "version command", cmdName: "version", expected: true},
		{name: "help command", cmdName: "help", expected: true},
		{name: "completion command", cmdName: "completion", expected: true},
		{name: "bash completion child", cmdName: "bash", parentName: "completion", expected: true},
		{name: "zsh completion child", cmdName: "zsh", parentName: "completion", expected: true},
		{name: "fish completion child", cmdName: "fish", parentName: "completion", expected: true},
		{name: "powershell completion child", cmdName: "powershell", parentName: "completion", expected: true},
		{name: "bash standalone", cmdName: "bash", expected: true},
		{name: "zsh standalone", cmdName: "zsh", expected: true},
		{name: "resource command", cmdName: "configmaps", parentName: "kor", expected: false},
		{name: "all command", cmdName: "all", expected: false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cmd := &cobra.Command{Use: c.cmdName}
			if c.parentName != "" {
				parent := &cobra.Command{Use: c.parentName}
				parent.AddCommand(cmd)
			}

			got := shouldSkipKubeInitialization(cmd)
			if got != c.expected {
				t.Errorf("Expected %v, got %v", c.expected, got)
			}
		})
	}
}

func TestExecName(t *testing.T) {
	if name := execName(); name != "kor" {
		t.Errorf("Expected kor, got %s", name)
	}
}

func TestRunContextTimeout(t *testing.T) {
	cases := []struct {
		name         string
		cmdName      string
		timeout      time.Duration
		wantDeadline bool
	}{
		{name: "no timeout", cmdName: "configmap", timeout: 0, wantDeadline: false},
		{name: "timeout on one-shot command", cmdName: "configmap", timeout: time.Minute, wantDeadline: true},
		{name: "exporter keeps command context", cmdName: exporterCmd.Name(), timeout: time.Minute, wantDeadline: false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			saveRunState(t)
			opts.Timeout = c.timeout

			cmd := &cobra.Command{Use: c.cmdName}
			cmd.SetContext(context.Background())

			ctx := runContext(cmd)
			deadline, ok := ctx.Deadline()
			if ok != c.wantDeadline {
				t.Fatalf("Expected deadline %v, got %v", c.wantDeadline, ok)
			}
			if ok && time.Until(deadline) > c.timeout {
				t.Errorf("Expected deadline within %s, got %s", c.timeout, time.Until(deadline))
			}
		})
	}
}

func saveRunState(t *testing.T) {
	t.Helper()
	prevTimeout, prevCancel, prevCtx := opts.Timeout, cancelRunTimeout, runCtx
	t.Cleanup(func() {
		cancelRunTimeout()
		opts.Timeout, cancelRunTimeout, runCtx = prevTimeout, prevCancel, prevCtx
	})
}

func TestIncompleteRunError(t *testing.T) {
	t.Run("run finished in time", func(t *testing.T) {
		saveRunState(t)
		opts.Timeout = time.Minute
		cmd := &cobra.Command{Use: "configmap"}
		cmd.SetContext(context.Background())
		runContext(cmd)

		if err := incompleteRunError(); err != nil {
			t.Fatalf("Expected no error, got %v", err)
		}
	})

	t.Run("run timed out", func(t *testing.T) {
		saveRunState(t)
		opts.Timeout = time.Millisecond
		cmd := &cobra.Command{Use: "configmap"}
		cmd.SetContext(context.Background())
		ctx := runContext(cmd)
		<-ctx.Done()

		err := incompleteRunError()
		if err == nil || !strings.Contains(err.Error(), "timed out") {
			t.Fatalf("Expected a timeout error, got %v", err)
		}
	})

	t.Run("run interrupted", func(t *testing.T) {
		saveRunState(t)
		opts.Timeout = 0
		parent, cancel := context.WithCancel(context.Background())
		cmd := &cobra.Command{Use: "configmap"}
		cmd.SetContext(parent)
		runContext(cmd)
		cancel()

		err := incompleteRunError()
		if err == nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("Expected an interruption error, got %v", err)
		}
	})
}
