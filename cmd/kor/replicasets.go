package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewReplicaSetCmd returns the command that finds unused ReplicaSets.
func NewReplicaSetCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.ReplicaSet.CommandName(),
		Aliases: kinds.ReplicaSet.CommandAliases(),
		Short:   "Gets unused " + kinds.ReplicaSet.DisplayPlural(),
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedReplicaSets),
	}
}
