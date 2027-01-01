package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewStatefulSetCmd returns the command that finds unused StatefulSets.
func NewStatefulSetCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.StatefulSet.CommandName(),
		Aliases: kinds.StatefulSet.CommandAliases(),
		Short:   "Gets unused " + kinds.StatefulSet.DisplayPlural(),
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedStatefulSets),
	}
}
