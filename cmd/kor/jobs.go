package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewJobCmd returns the command that finds unused Jobs.
func NewJobCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "job",
		Aliases: []string{"jobs"},
		Short:   "Gets unused Jobs",
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedJobs),
	}
}
