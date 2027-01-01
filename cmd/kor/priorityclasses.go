package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewPriorityClassCmd returns the command that finds unused PriorityClasses.
func NewPriorityClassCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.PriorityClass.CommandName(),
		Aliases: kinds.PriorityClass.CommandAliases(),
		Short:   "Gets unused " + kinds.PriorityClass.DisplayPlural(),
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedPriorityClasses),
	}
}
