package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewClusterRoleCmd returns the command that finds unused cluster roles.
func NewClusterRoleCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "clusterrole",
		Aliases: []string{"clusterroles"},
		Short:   "Gets unused cluster roles",
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedClusterRoles),
	}
}
