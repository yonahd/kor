package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewDaemonSetCmd returns the command that finds unused daemonSets.
func NewDaemonSetCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "daemonset",
		Aliases: []string{"ds", "daemonsets"},
		Short:   "Gets unused daemonSets",
		Args:    cobra.ExactArgs(0),
		Run:     config.RunUnused(cfg, resources.GetUnusedDaemonSets),
	}
}
