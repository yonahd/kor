package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewJobCmd returns the command that finds unused jobs.
func NewJobCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "job",
		Aliases: []string{"jobs"},
		Short:   "Gets unused jobs",
		Args:    cobra.ExactArgs(0),
		Run:     config.RunUnused(cfg, resources.GetUnusedJobs),
	}
}
