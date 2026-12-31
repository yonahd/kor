package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewPodCmd returns the command that finds unused Pods.
func NewPodCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "pod",
		Aliases: []string{"po", "pods"},
		Short:   "Gets unused Pods",
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedPods),
	}
}
