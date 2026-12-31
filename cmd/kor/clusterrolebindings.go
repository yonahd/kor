package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewClusterRoleBindingCmd returns the command that finds unused ClusterRoleBindings.
func NewClusterRoleBindingCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.ClusterRoleBinding.CommandName(),
		Aliases: kinds.ClusterRoleBinding.CommandAliases(),
		Short:   "Gets unused " + kinds.ClusterRoleBinding.DisplayPlural(),
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedClusterRoleBindings),
	}
}
