package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewClusterRoleBindingCmd returns the command that finds unused cluster role bindings.
func NewClusterRoleBindingCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "clusterrolebinding",
		Aliases: []string{"clusterrolebindings"},
		Short:   "Gets unused cluster role bindings",
		Args:    cobra.ExactArgs(0),
		Run:     config.RunUnused(cfg, resources.GetUnusedClusterRoleBindings),
	}
}
