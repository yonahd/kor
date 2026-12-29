package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewConfigMapCmd returns the command that finds unused configmaps.
func NewConfigMapCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "configmap",
		Aliases: []string{"cm", "configmaps"},
		Short:   "Gets unused configmaps",
		Args:    cobra.ExactArgs(0),
		Run:     config.RunUnusedWithDynamicClient(cfg, resources.GetUnusedConfigmaps),
	}
}
