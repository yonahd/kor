package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewDeploymentCmd returns the command that finds unused deployments.
func NewDeploymentCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "deployment",
		Aliases: []string{"deploy", "deployments"},
		Short:   "Gets unused deployments",
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedDeployments),
	}
}
