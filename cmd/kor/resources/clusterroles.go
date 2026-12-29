package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewClusterRoleCmd returns the command that finds unused cluster roles.
func NewClusterRoleCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "clusterrole",
		Aliases: []string{"clusterroles"},
		Short:   "Gets unused cluster roles",
		Args:    cobra.NoArgs,
		Run:     config.RunUnused(cfg, resources.GetUnusedClusterRoles),
	}
}
