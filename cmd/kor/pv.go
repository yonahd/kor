package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewPVCmd returns the command that finds unused PVs.
func NewPVCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.PersistentVolume.CommandName(),
		Aliases: kinds.PersistentVolume.CommandAliases(),
		Short:   "Gets unused " + kinds.PersistentVolume.DisplayPlural(),
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedPVs),
	}
}
