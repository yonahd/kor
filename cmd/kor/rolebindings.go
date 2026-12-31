package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewRoleBindingCmd returns the command that finds unused role bindings.
func NewRoleBindingCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "rolebinding",
		Aliases: []string{"rolebindings"},
		Short:   "Gets unused role bindings",
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedRoleBindings),
	}
}
