package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewAllCmd returns the command that finds unused resources of all kinds.
func NewAllCmd(cfg *Config) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "all",
		Short: "Gets unused resources",
		Args:  cobra.ExactArgs(0),
		Run: func(cmd *cobra.Command, args []string) {
			clientset := kor.GetKubeClient(cfg.Kubeconfig)
			apiExtClient := kor.GetAPIExtensionsClient(cfg.Kubeconfig)
			dynamicClient := kor.GetDynamicClient(cfg.Kubeconfig)
			kor.SetNamespacedFlagState(cmd.Flags().Changed("namespaced"))

			response, err := kor.GetUnusedAll(&cfg.FilterOptions, clientset, apiExtClient, dynamicClient, cfg.OutputFormat, cfg.Opts)
			cfg.printResponse(response, err)
		},
	}

	cmd.Flags().BoolVar(&cfg.Opts.Namespaced, "namespaced", true, "If false, non-namespaced resources will be returned, otherwise returning namespaced resources by default. If not used, both are returned")

	return cmd
}
