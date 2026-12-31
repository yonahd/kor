package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewPodCmd returns the command that finds unused Pods.
func NewPodCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.Pod.CommandName(),
		Aliases: kinds.Pod.CommandAliases(),
		Short:   "Gets unused " + kinds.Pod.DisplayPlural(),
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedPods),
	}
}
