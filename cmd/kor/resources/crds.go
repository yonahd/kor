package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewCrdCmd returns the command that finds unused crds.
func NewCrdCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "customresourcedefinition",
		Aliases: []string{"crd", "crds", "customresourcedefinitions"},
		Short:   "Gets unused crds",
		Args:    cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			apiExtClient := core.GetAPIExtensionsClient(cfg.Kubeconfig)
			dynamicClient := core.GetDynamicClient(cfg.Kubeconfig)

			response, err := resources.GetUnusedCrds(&cfg.FilterOptions, apiExtClient, dynamicClient, cfg.OutputFormat, cfg.Opts)
			cfg.PrintResponse(response, err)
		},
	}
}
