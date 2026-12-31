package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewHPACmd returns the command that finds unused HPAs.
func NewHPACmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.HorizontalPodAutoscaler.CommandName(),
		Aliases: kinds.HorizontalPodAutoscaler.CommandAliases(),
		Short:   "Gets unused " + kinds.HorizontalPodAutoscaler.DisplayPlural(),
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedHPAs),
	}
}
