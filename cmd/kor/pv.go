package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewPVCmd returns the command that finds unused PVs.
func NewPVCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "persistentvolume",
		Aliases: []string{"pv", "persistentvolumes"},
		Short:   "Gets unused PVs",
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedPVs),
	}
}
