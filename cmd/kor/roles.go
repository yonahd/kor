package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewRoleCmd returns the command that finds unused Roles.
func NewRoleCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.Role.CommandName(),
		Aliases: kinds.Role.CommandAliases(),
		Short:   "Gets unused " + kinds.Role.DisplayPlural(),
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedRoles),
	}
}
