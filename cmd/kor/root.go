package kor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/cmd/kor/crds"
	"github.com/yonahd/kor/cmd/kor/resources"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/filters"
	"github.com/yonahd/kor/pkg/kor"
)

func execName() string {
	n := "kor"
	if strings.HasPrefix(filepath.Base(os.Args[0]), "kubectl-") {
		return "kubectl-" + n
	}

	return n
}

// Config holds the values of the global flags, and the state of the current run that
// only the root command needs. The zero value is ready to use.
type Config struct {
	config.Config

	// runCtx is the context runContext returned for the current run.
	runCtx context.Context
	// cancelRunTimeout releases the deadline set by runContext; nil without one.
	cancelRunTimeout context.CancelFunc
}

// New returns the kor root command with all its subcommands. Their global flags are bound to cfg.
func New(cfg *Config) *cobra.Command {
	cmd := &cobra.Command{
		Use:   execName(),
		Short: "kor - a CLI to discover unused Kubernetes resources",
		Long: `kor is a CLI to discover unused Kubernetes resources
	kor can currently discover unused configmaps and secrets`,
		Args: cobra.MinimumNArgs(1),
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			if cfg.Opts.Timeout < 0 {
				return fmt.Errorf("--timeout must not be negative, got %s", cfg.Opts.Timeout)
			}
			if cfg.Opts.NotReadyThreshold < 0 {
				return fmt.Errorf("--not-ready-threshold must not be negative, got %s", cfg.Opts.NotReadyThreshold)
			}
			cfg.FilterOptions.Context = cfg.runContext(cmd)
			if shouldSkipKubeInitialization(cmd) {
				return nil
			}

			core.ResetImpersonatedUser()
			if cmd.Flags().Changed("as") {
				core.SetImpersonatedUser(cfg.ImpersonateUser)
			}

			if cfg.Opts.ClusterName == "" {
				cfg.Opts.ClusterName = core.GetClusterName(cfg.Kubeconfig)
			}

			initKindsList(cfg.FilterOptions.Context, cfg.Kubeconfig)
			return nil
		},
		Run: func(cmd *cobra.Command, args []string) {
			resourceNames := args[0]

			clientset := core.GetKubeClient(cfg.Kubeconfig)
			apiExtClient := core.GetAPIExtensionsClient(cfg.Kubeconfig)
			dynamicClient := core.GetDynamicClient(cfg.Kubeconfig)

			response, err := kor.GetUnusedMulti(resourceNames, &cfg.FilterOptions, clientset, apiExtClient, dynamicClient, cfg.OutputFormat, cfg.Opts)
			cfg.PrintResponse(response, err)
		},
	}

	initFlags(cmd, cfg)
	initViper(cmd, cfg)
	addFilterOptionsFlag(cmd, &cfg.FilterOptions)

	cmd.AddCommand(
		NewAllCmd(cfg),
		NewExporterCmd(cfg),
		NewVersionCmd(),
	)
	cmd.AddCommand(resources.Commands(&cfg.Config)...)
	cmd.AddCommand(crds.Commands(&cfg.Config)...)

	return cmd
}

// initKindsList discovers the cluster's resource kinds. The discovery client
// takes no context, so the call runs in the background and is abandoned when
// ctx ends; otherwise an unresponsive API server would hang kor regardless of
// --timeout.
func initKindsList(ctx context.Context, kubeconfig string) {
	// Only initialize if not already done
	if core.ResourceKindList != nil {
		return
	}
	clientset := core.GetKubeClient(kubeconfig)
	done := make(chan map[string]core.ResourceKind, 1)
	go func() {
		kinds, _ := core.GetResourceKinds(clientset)
		done <- kinds
	}()
	select {
	case core.ResourceKindList = <-done:
	case <-ctx.Done():
		fmt.Fprintf(os.Stderr, "Failed to discover resource kinds: %v\n", ctx.Err())
	}
}

func initFlags(cmd *cobra.Command, cfg *Config) {
	cmd.PersistentFlags().StringVarP(&cfg.Kubeconfig, "kubeconfig", "k", "", "Path to kubeconfig file (optional)")
	cmd.PersistentFlags().StringVar(&cfg.ImpersonateUser, "as", "", "Username to impersonate for this run only, kubeconfig is not modified. Set to empty to ignore impersonation configured in kubeconfig")
	cmd.PersistentFlags().StringVarP(&cfg.OutputFormat, "output", "o", "table", "Output format (table, json or yaml)")
	cmd.PersistentFlags().StringVar(&cfg.Opts.WebhookURL, "slack-webhook-url", "", "Slack webhook URL to send notifications to")
	cmd.PersistentFlags().StringVar(&cfg.Opts.Channel, "slack-channel", "", "Slack channel to send notifications to, requires --slack-auth-token to be set")
	cmd.PersistentFlags().StringVar(&cfg.Opts.Token, "slack-auth-token", "", "Slack auth token to send notifications to, requires --slack-channel to be set")
	cmd.PersistentFlags().StringVar(&cfg.Opts.ClusterName, "cluster-name", "", "Override the cluster name shown in CLI output and Slack notifications")
	cmd.PersistentFlags().BoolVar(&cfg.Opts.DeleteFlag, "delete", false, "Delete unused resources")
	cmd.PersistentFlags().BoolVar(&cfg.Opts.NoInteractive, "no-interactive", false, "Do not prompt for confirmation when deleting resources. Be careful when using this flag!")
	cmd.PersistentFlags().BoolVarP(&cfg.Opts.Verbose, "verbose", "v", false, "Verbose output (print empty namespaces)")
	cmd.PersistentFlags().StringVar(&cfg.Opts.GroupBy, "group-by", "namespace", "Group output by (namespace, resource)")
	cmd.PersistentFlags().DurationVar(&cfg.Opts.Timeout, "timeout", 0, "Maximum time for Kubernetes API calls, e.g. 30s or 5m (0 means no limit). Applies to the whole run, including waiting for --delete confirmation; for the exporter, to each collection cycle")
	cmd.PersistentFlags().DurationVar(&cfg.Opts.NotReadyThreshold, "not-ready-threshold", 15*time.Minute, "How long a node must be NotReady before it can be reported as unused")
	cmd.PersistentFlags().BoolVar(&cfg.Opts.ShowReason, "show-reason", false, "Print reason resource is considered unused")
}

func initViper(cmd *cobra.Command, cfg *Config) {
	v := viper.New()
	if err := v.BindEnv("slack-webhook-url", "SLACK_WEBHOOK_URL"); err != nil {
		fmt.Printf("Error binding SLACK_WEBHOOK_URL: %v\n", err)
	}
	if err := v.BindEnv("slack-auth-token", "SLACK_AUTH_TOKEN"); err != nil {
		fmt.Printf("Error binding SLACK_AUTH_TOKEN: %v\n", err)
	}

	v.AutomaticEnv()

	if err := v.BindPFlag("slack-webhook-url", cmd.PersistentFlags().Lookup("slack-webhook-url")); err != nil {
		fmt.Printf("Error binding flag --slack-webhook-url: %v\n", err)
	}

	if err := v.BindPFlag("slack-auth-token", cmd.PersistentFlags().Lookup("slack-auth-token")); err != nil {
		fmt.Printf("Error binding flag --slack-auth-token: %v\n", err)
	}

	cfg.Opts.WebhookURL = v.GetString("slack-webhook-url")
	cfg.Opts.Token = v.GetString("slack-auth-token")

	cfg.Opts.WebhookURL = os.ExpandEnv(cfg.Opts.WebhookURL)
	cfg.Opts.Token = os.ExpandEnv(cfg.Opts.Token)
}

func Execute() {
	ExecuteContext(context.Background())
}

func ExecuteContext(parent context.Context) {
	if parent == nil {
		parent = context.Background()
	}
	var cfg Config
	cmd := New(&cfg)
	_ = cmd.ParseFlags(os.Args)
	if err := cfg.FilterOptions.Validate(); err != nil {
		fmt.Fprintf(os.Stderr, "Error while validating filter options '%s'", err)
		os.Exit(1)
	}
	cfg.FilterOptions.Modify()
	defer cfg.releaseTimeout()
	if err := cmd.ExecuteContext(parent); err != nil {
		fmt.Fprintf(os.Stderr, "Error while executing your CLI '%s'", err)
		os.Exit(1)
	}
	// Scanners report API errors on stderr and carry on, so a run whose
	// context ended still prints a result. Exit non-zero so that partial
	// result is not mistaken for "nothing unused".
	if err := cfg.incompleteRunError(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %s\n", err)
		cfg.releaseTimeout()
		os.Exit(1)
	}
}

// releaseTimeout releases the deadline set by runContext, if there is one.
func (cfg *Config) releaseTimeout() {
	if cfg.cancelRunTimeout != nil {
		cfg.cancelRunTimeout()
	}
}

// incompleteRunError reports whether the run's context ended before the
// command returned, which means its output may be missing resources.
func (cfg *Config) incompleteRunError() error {
	if cfg.runCtx == nil {
		return nil
	}
	err := cfg.runCtx.Err()
	switch {
	case err == nil:
		return nil
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("timed out after %s (--timeout), the results may be incomplete", cfg.Opts.Timeout)
	default:
		return fmt.Errorf("interrupted, the results may be incomplete: %w", err)
	}
}

// runContext returns the context for Kubernetes API calls of cmd. With
// --timeout set, one-shot commands get a deadline for the whole run; the
// exporter is long-running and applies the timeout to each collection cycle
// itself, so it keeps the undeadlined command context.
func (cfg *Config) runContext(cmd *cobra.Command) context.Context {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	if cfg.Opts.Timeout > 0 && cmd.Name() != exporterCmdName {
		ctx, cfg.cancelRunTimeout = context.WithTimeout(ctx, cfg.Opts.Timeout)
	}
	cfg.runCtx = ctx
	return ctx
}

func addFilterOptionsFlag(cmd *cobra.Command, opts *filters.Options) {
	cmd.PersistentFlags().StringSliceVarP(&opts.ExcludeLabels, "exclude-labels", "l", opts.ExcludeLabels, "Selector to filter out, Example: --exclude-labels key1=value1,key2=value2. If --include-labels is set, --exclude-labels will be ignored")
	cmd.PersistentFlags().StringVar(&opts.NewerThan, "newer-than", opts.NewerThan, "The maximum age of the resources to be considered unused. This flag cannot be used together with older-than flag. Example: --newer-than=1h2m")
	cmd.PersistentFlags().StringVar(&opts.OlderThan, "older-than", opts.OlderThan, "The minimum age of the resources to be considered unused. This flag cannot be used together with newer-than flag. Example: --older-than=1h2m")
	cmd.PersistentFlags().StringVar(&opts.IncludeLabels, "include-labels", opts.IncludeLabels, "Selector to filter in, Example: --include-labels key1=value1 (currently supports one label)")
	cmd.PersistentFlags().StringSliceVarP(&opts.ExcludeNamespaces, "exclude-namespaces", "e", opts.ExcludeNamespaces, "Namespaces to be excluded, split by commas. Example: --exclude-namespaces ns1,ns2,ns3. If --include-namespaces is set, --exclude-namespaces will be ignored")
	cmd.PersistentFlags().StringSliceVarP(&opts.IncludeNamespaces, "include-namespaces", "n", opts.IncludeNamespaces, "Namespaces to run on, split by commas. Example: --include-namespaces ns1,ns2,ns3. If set, non-namespaced resources will be ignored")
	cmd.PersistentFlags().BoolVar(&opts.IgnoreOwnerReferences, "ignore-owner-references", false, "Skip resources that have ownerReferences set (for all resource types)")
	cmd.PersistentFlags().BoolVar(&opts.SkipNamespaceValidation, "skip-namespace-validation", false, "Skip namespace existence validation (requires --include-namespaces). Use in permission-limited clusters with only Role/RoleBinding")
}

// shouldSkipKubeInitialization determines if a command should skip kubeconfig initialization.
func shouldSkipKubeInitialization(cmd *cobra.Command) bool {
	cmdName := cmd.Name()

	if cmdName == "version" || cmdName == "help" || cmdName == "completion" {
		return true
	}

	if cmd.Parent() != nil && cmd.Parent().Name() == "completion" {
		return true
	}

	shellCompletionCommands := []string{"bash", "zsh", "fish", "powershell"}
	for _, shellCmd := range shellCompletionCommands {
		if cmdName == shellCmd {
			return true
		}
	}

	return false
}
