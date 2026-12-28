package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewPodCmd returns the command that finds unused pods.
func NewPodCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "pod",
		Aliases: []string{"po", "pods"},
		Short:   "Gets unused pods",
		Args:    cobra.ExactArgs(0),
		Run:     config.RunUnused(cfg, resources.GetUnusedPods),
	}
}
