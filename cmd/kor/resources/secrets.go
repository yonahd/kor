package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewSecretCmd returns the command that finds unused secrets.
func NewSecretCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "secret",
		Aliases: []string{"secrets"},
		Short:   "Gets unused secrets",
		Args:    cobra.NoArgs,
		Run:     config.RunUnusedWithDynamicClient(cfg, resources.GetUnusedSecrets),
	}
}
