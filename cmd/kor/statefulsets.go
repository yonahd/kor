package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewStatefulSetCmd returns the command that finds unused statefulSets.
func NewStatefulSetCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "statefulset",
		Aliases: []string{"sts", "statefulsets"},
		Short:   "Gets unused statefulSets",
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedStatefulSets),
	}
}
