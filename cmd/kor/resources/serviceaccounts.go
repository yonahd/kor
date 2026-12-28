package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewServiceAccountCmd returns the command that finds unused service accounts.
func NewServiceAccountCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "serviceaccount",
		Aliases: []string{"sa", "serviceaccounts"},
		Short:   "Gets unused service accounts",
		Args:    cobra.ExactArgs(0),
		Run:     config.RunUnused(cfg, resources.GetUnusedServiceAccounts),
	}
}
