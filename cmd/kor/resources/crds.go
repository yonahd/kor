package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewCrdCmd returns the command that finds unused crds.
func NewCrdCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "customresourcedefinition",
		Aliases: []string{"crd", "crds", "customresourcedefinitions"},
		Short:   "Gets unused crds",
		Args:    cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			apiExtClient := kor.GetAPIExtensionsClient(cfg.Kubeconfig)
			dynamicClient := kor.GetDynamicClient(cfg.Kubeconfig)

			response, err := kor.GetUnusedCrds(&cfg.FilterOptions, apiExtClient, dynamicClient, cfg.OutputFormat, cfg.Opts)
			cfg.printResponse(response, err)
		},
	}
}
