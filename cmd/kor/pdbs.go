package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewPDBCmd returns the command that finds unused PDBs.
func NewPDBCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.PodDisruptionBudget.CommandName(),
		Aliases: kinds.PodDisruptionBudget.CommandAliases(),
		Short:   "Gets unused " + kinds.PodDisruptionBudget.DisplayPlural(),
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedPDBs),
	}
}
