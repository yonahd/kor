package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewPdbCmd returns the command that finds unused pdbs.
func NewPdbCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "poddisruptionbudget",
		Aliases: []string{"pdb", "poddisruptionbudgets"},
		Short:   "Gets unused pdbs",
		Args:    cobra.NoArgs,
		Run:     config.RunUnused(cfg, resources.GetUnusedPdbs),
	}
}
