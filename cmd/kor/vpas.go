package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewVPACmd returns the command that finds unused VPAs.
func NewVPACmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.VerticalPodAutoscaler.CommandName(),
		Aliases: kinds.VerticalPodAutoscaler.CommandAliases(),
		Short:   "Gets unused " + kinds.VerticalPodAutoscaler.DisplayPlural(),
		Args:    cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			clientset := kor.GetKubeClient(cfg.Kubeconfig)
			dynamicClient := kor.GetDynamicClient(cfg.Kubeconfig)

			response, err := kor.GetUnusedVPAs(&cfg.FilterOptions, clientset, dynamicClient, cfg.OutputFormat, cfg.Opts)
			cfg.printResponse(response, err)
		},
	}
}
