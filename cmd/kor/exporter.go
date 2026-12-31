package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

const exporterCmdName = "exporter"

// NewExporterCmd returns the command that serves the unused resources as Prometheus metrics.
func NewExporterCmd(cfg *Config) *cobra.Command {
	var (
		resourceList []string
		port         uint16
		metricsPath  string
	)

	cmd := &cobra.Command{
		Use:   exporterCmdName,
		Short: "start prometheus exporter",
		Args:  cobra.ExactArgs(0),
		PreRunE: func(cmd *cobra.Command, args []string) error {
			return kor.ValidateMetricsPath(metricsPath)
		},
		Run: func(cmd *cobra.Command, args []string) {
			clientset := kor.GetKubeClient(cfg.Kubeconfig)
			apiExtClient := kor.GetAPIExtensionsClient(cfg.Kubeconfig)
			dynamicClient := kor.GetDynamicClient(cfg.Kubeconfig)
			kor.SetNamespacedFlagState(cmd.Flags().Changed("namespaced"))
			kor.Exporter(&cfg.FilterOptions, clientset, apiExtClient, dynamicClient, "json", cfg.Opts, resourceList, port, metricsPath)
			// The exporter runs until its context is cancelled, so that is a
			// normal stop rather than an incomplete run.
			cfg.runCtx = nil
		},
	}

	cmd.Flags().StringSliceVarP(&resourceList, "resources", "r", nil, "Comma-separated list of resources to monitor (e.g., deployment,service)")
	cmd.Flags().Uint16Var(&port, "port", kor.DefaultExporterPort, "Port to serve the Prometheus metrics on")
	cmd.Flags().StringVar(&metricsPath, "metrics-path", kor.DefaultExporterMetricsPath, "URL path to serve the Prometheus metrics on")
	cmd.Flags().BoolVar(&cfg.Opts.Namespaced, "namespaced", true, "If false, non-namespaced resources will be returned, otherwise returning namespaced resources by default. If not used, both are returned")

	return cmd
}
