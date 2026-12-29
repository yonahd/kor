package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewRoleCmd returns the command that finds unused roles.
func NewRoleCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "role",
		Aliases: []string{"roles"},
		Short:   "Gets unused roles",
		Args:    cobra.NoArgs,
		Run:     config.RunUnused(cfg, resources.GetUnusedRoles),
	}
}
