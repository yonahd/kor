package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewJobCmd returns the command that finds unused Jobs.
func NewJobCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.Job.CommandName(),
		Aliases: kinds.Job.CommandAliases(),
		Short:   "Gets unused " + kinds.Job.DisplayPlural(),
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedJobs),
	}
}
