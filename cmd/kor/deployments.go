package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewDeploymentCmd returns the command that finds unused Deployments.
func NewDeploymentCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.Deployment.CommandName(),
		Aliases: kinds.Deployment.CommandAliases(),
		Short:   "Gets unused " + kinds.Deployment.DisplayPlural(),
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedDeployments),
	}
}
