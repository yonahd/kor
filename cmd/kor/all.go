package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/kor"
)

// NewAllCmd returns the command that finds unused resources of all kinds.
func NewAllCmd(cfg *Config) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "all",
		Short: "Gets unused resources",
		Args:  cobra.ExactArgs(0),
		Run: func(cmd *cobra.Command, args []string) {
			clientset := core.GetKubeClient(cfg.Kubeconfig)
			apiExtClient := core.GetAPIExtensionsClient(cfg.Kubeconfig)
			dynamicClient := core.GetDynamicClient(cfg.Kubeconfig)
			kor.SetNamespacedFlagState(cmd.Flags().Changed("namespaced"))

			response, err := kor.GetUnusedAll(&cfg.FilterOptions, clientset, apiExtClient, dynamicClient, cfg.OutputFormat, cfg.Opts)
			cfg.PrintResponse(response, err)
		},
	}

	cmd.Flags().BoolVar(&cfg.Opts.Namespaced, "namespaced", true, "If false, non-namespaced resources will be returned, otherwise returning namespaced resources by default. If not used, both are returned")
	cmd.Flags().BoolVar(&cfg.Opts.IncludeCRDs, "include-crds", false, "Also find unused CRD-backed resources (e.g. ServiceMonitor)")

	return cmd
}
