package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewDeploymentCmd returns the command that finds unused deployments.
func NewDeploymentCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "deployment",
		Aliases: []string{"deploy", "deployments"},
		Short:   "Gets unused deployments",
		Args:    cobra.ExactArgs(0),
		Run:     config.RunUnused(cfg, resources.GetUnusedDeployments),
	}
}
