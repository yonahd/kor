package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewClusterRoleCmd returns the command that finds unused ClusterRoles.
func NewClusterRoleCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.ClusterRole.CommandName(),
		Aliases: kinds.ClusterRole.CommandAliases(),
		Short:   "Gets unused " + kinds.ClusterRole.DisplayPlural(),
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedClusterRoles),
	}
}
