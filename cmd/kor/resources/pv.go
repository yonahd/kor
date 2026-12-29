package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewPvCmd returns the command that finds unused pvs.
func NewPvCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "persistentvolume",
		Aliases: []string{"pv", "persistentvolumes"},
		Short:   "Gets unused pvs",
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedPvs),
	}
}
