package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewPdbCmd returns the command that finds unused pdbs.
func NewPdbCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "poddisruptionbudget",
		Aliases: []string{"pdb", "poddisruptionbudgets"},
		Short:   "Gets unused pdbs",
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedPdbs),
	}
}
