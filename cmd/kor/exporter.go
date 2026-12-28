package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/kor"
)

const exporterCmdName = "exporter"

// NewExporterCmd returns the command that serves the unused resources as Prometheus metrics.
func NewExporterCmd(cfg *Config) *cobra.Command {
	var resourceList []string

	cmd := &cobra.Command{
		Use:   exporterCmdName,
		Short: "start prometheus exporter",
		Args:  cobra.ExactArgs(0),
		Run: func(cmd *cobra.Command, args []string) {
			clientset := core.GetKubeClient(cfg.Kubeconfig)
			apiExtClient := core.GetAPIExtensionsClient(cfg.Kubeconfig)
			dynamicClient := core.GetDynamicClient(cfg.Kubeconfig)
			kor.SetNamespacedFlagState(cmd.Flags().Changed("namespaced"))
			kor.Exporter(&cfg.FilterOptions, clientset, apiExtClient, dynamicClient, "json", cfg.Opts, resourceList)
			// The exporter runs until its context is cancelled, so that is a
			// normal stop rather than an incomplete run.
			cfg.runCtx = nil
		},
	}

	cmd.Flags().StringSliceVarP(&resourceList, "resources", "r", nil, "Comma-separated list of resources to monitor (e.g., deployment,service)")
	cmd.Flags().BoolVar(&cfg.Opts.Namespaced, "namespaced", true, "If false, non-namespaced resources will be returned, otherwise returning namespaced resources by default. If not used, both are returned")
	cmd.Flags().BoolVar(&cfg.Opts.IncludeCRDs, "include-crds", false, "Also find unused CRD-backed resources (e.g. ServiceMonitor)")

	return cmd
}
