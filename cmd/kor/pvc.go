package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewPVCCmd returns the command that finds unused PVCs.
func NewPVCCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.PersistentVolumeClaim.CommandName(),
		Aliases: kinds.PersistentVolumeClaim.CommandAliases(),
		Short:   "Gets unused " + kinds.PersistentVolumeClaim.DisplayPlural(),
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedPVCs),
	}
}
