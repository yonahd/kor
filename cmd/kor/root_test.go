package kor

import (
	"context"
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
			prevTimeout, prevCancel := opts.Timeout, cancelRunTimeout
			t.Cleanup(func() {
				cancelRunTimeout()
				opts.Timeout, cancelRunTimeout = prevTimeout, prevCancel
			})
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
