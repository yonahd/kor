package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewRoleCmd returns the command that finds unused Roles.
func NewRoleCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "role",
		Aliases: []string{"roles"},
		Short:   "Gets unused Roles",
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedRoles),
	}
}
