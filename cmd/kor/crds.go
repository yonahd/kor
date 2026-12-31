package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewCRDCmd returns the command that finds unused CRDs.
func NewCRDCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.CustomResourceDefinition.CommandName(),
		Aliases: kinds.CustomResourceDefinition.CommandAliases(),
		Short:   "Gets unused " + kinds.CustomResourceDefinition.DisplayPlural(),
		Args:    cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			apiExtClient := kor.GetAPIExtensionsClient(cfg.Kubeconfig)
			dynamicClient := kor.GetDynamicClient(cfg.Kubeconfig)

			response, err := kor.GetUnusedCRDs(&cfg.FilterOptions, apiExtClient, dynamicClient, cfg.OutputFormat, cfg.Opts)
			cfg.printResponse(response, err)
		},
	}
}
