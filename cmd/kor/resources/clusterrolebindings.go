package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewClusterRoleBindingCmd returns the command that finds unused cluster role bindings.
func NewClusterRoleBindingCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "clusterrolebinding",
		Aliases: []string{"clusterrolebindings"},
		Short:   "Gets unused cluster role bindings",
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedClusterRoleBindings),
	}
}
