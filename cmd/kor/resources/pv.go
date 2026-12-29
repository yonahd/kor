package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewPvCmd returns the command that finds unused pvs.
func NewPvCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "persistentvolume",
		Aliases: []string{"pv", "persistentvolumes"},
		Short:   "Gets unused pvs",
		Args:    cobra.NoArgs,
		Run:     config.RunUnused(cfg, resources.GetUnusedPvs),
	}
}
