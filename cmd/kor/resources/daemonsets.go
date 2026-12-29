package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewDaemonSetCmd returns the command that finds unused daemonSets.
func NewDaemonSetCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "daemonset",
		Aliases: []string{"ds", "daemonsets"},
		Short:   "Gets unused daemonSets",
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedDaemonSets),
	}
}
