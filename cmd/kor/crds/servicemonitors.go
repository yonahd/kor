package crds

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/crds"
)

// NewServiceMonitorCmd returns the command that finds unused Prometheus Operator service monitors.
func NewServiceMonitorCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "servicemonitor",
		Aliases: []string{"smon", "servicemonitors"},
		Short:   "Gets unused Prometheus Operator service monitors",
		Args:    cobra.NoArgs,
		Run:     config.RunUnusedWithDynamicClient(cfg, crds.GetUnusedServiceMonitors),
	}
}
