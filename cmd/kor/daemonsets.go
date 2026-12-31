package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewDaemonSetCmd returns the command that finds unused DaemonSets.
func NewDaemonSetCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.DaemonSet.CommandName(),
		Aliases: kinds.DaemonSet.CommandAliases(),
		Short:   "Gets unused " + kinds.DaemonSet.DisplayPlural(),
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedDaemonSets),
	}
}
