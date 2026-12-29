package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewRoleBindingCmd returns the command that finds unused role bindings.
func NewRoleBindingCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "rolebinding",
		Aliases: []string{"rolebindings"},
		Short:   "Gets unused role bindings",
		Args:    cobra.ExactArgs(0),
		Run:     config.RunUnused(cfg, resources.GetUnusedRoleBindings),
	}
}
