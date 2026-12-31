package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewPDBCmd returns the command that finds unused PDBs.
func NewPDBCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "poddisruptionbudget",
		Aliases: []string{"pdb", "poddisruptionbudgets"},
		Short:   "Gets unused PDBs",
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedPDBs),
	}
}
