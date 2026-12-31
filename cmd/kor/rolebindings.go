package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewRoleBindingCmd returns the command that finds unused RoleBindings.
func NewRoleBindingCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.RoleBinding.CommandName(),
		Aliases: kinds.RoleBinding.CommandAliases(),
		Short:   "Gets unused " + kinds.RoleBinding.DisplayPlural(),
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedRoleBindings),
	}
}
