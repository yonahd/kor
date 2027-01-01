package kor

import (
	"context"
	"errors"
	"slices"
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

func TestNewBindsFlagsToItsOwnConfig(t *testing.T) {
	var first, second Config
	firstCmd, secondCmd := New(&first), New(&second)

	if err := firstCmd.ParseFlags([]string{"--output", "json", "--include-namespaces", "ns1", "--delete"}); err != nil {
		t.Fatalf("Failed to parse flags: %v", err)
	}
	if err := secondCmd.ParseFlags(nil); err != nil {
		t.Fatalf("Failed to parse flags: %v", err)
	}

	if first.OutputFormat != "json" || !slices.Equal(first.FilterOptions.IncludeNamespaces, []string{"ns1"}) || !first.Opts.DeleteFlag {
		t.Errorf("Expected the flags in the config of the parsed command, got %q %v %v", first.OutputFormat, first.FilterOptions.IncludeNamespaces, first.Opts.DeleteFlag)
	}
	if second.OutputFormat != "table" || len(second.FilterOptions.IncludeNamespaces) != 0 || second.Opts.DeleteFlag {
		t.Errorf("Expected defaults in the config of the other command, got %q %v %v", second.OutputFormat, second.FilterOptions.IncludeNamespaces, second.Opts.DeleteFlag)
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
		{name: "exporter keeps command context", cmdName: exporterCmdName, timeout: time.Minute, wantDeadline: false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg := &Config{}
			cfg.Opts.Timeout = c.timeout
			t.Cleanup(cfg.releaseTimeout)

			cmd := &cobra.Command{Use: c.cmdName}
			cmd.SetContext(context.Background())

			ctx := cfg.runContext(cmd)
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

func TestIncompleteRunError(t *testing.T) {
	t.Run("run finished in time", func(t *testing.T) {
		cfg := &Config{}
		cfg.Opts.Timeout = time.Minute
		t.Cleanup(cfg.releaseTimeout)
		cmd := &cobra.Command{Use: "configmap"}
		cmd.SetContext(context.Background())
		cfg.runContext(cmd)

		if err := cfg.incompleteRunError(); err != nil {
			t.Fatalf("Expected no error, got %v", err)
		}
	})

	t.Run("run timed out", func(t *testing.T) {
		cfg := &Config{}
		cfg.Opts.Timeout = time.Millisecond
		t.Cleanup(cfg.releaseTimeout)
		cmd := &cobra.Command{Use: "configmap"}
		cmd.SetContext(context.Background())
		ctx := cfg.runContext(cmd)
		<-ctx.Done()

		err := cfg.incompleteRunError()
		if err == nil || !strings.Contains(err.Error(), "timed out") {
			t.Fatalf("Expected a timeout error, got %v", err)
		}
	})

	t.Run("run interrupted", func(t *testing.T) {
		cfg := &Config{}
		parent, cancel := context.WithCancel(context.Background())
		cmd := &cobra.Command{Use: "configmap"}
		cmd.SetContext(parent)
		cfg.runContext(cmd)
		cancel()

		err := cfg.incompleteRunError()
		if err == nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("Expected an interruption error, got %v", err)
		}
	})
}
