package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewPvcCmd returns the command that finds unused pvcs.
func NewPvcCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "persistentvolumeclaim",
		Aliases: []string{"pvc", "persistentvolumeclaims"},
		Short:   "Gets unused pvcs",
		Args:    cobra.NoArgs,
		Run:     config.RunUnused(cfg, resources.GetUnusedPvcs),
	}
}
