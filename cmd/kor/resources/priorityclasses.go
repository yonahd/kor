package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewPriorityClassCmd returns the command that finds unused priorityClasses.
func NewPriorityClassCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "priorityclass",
		Aliases: []string{"pc", "priorityclasses"},
		Short:   "Gets unused priorityClasses",
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedPriorityClasses),
	}
}
