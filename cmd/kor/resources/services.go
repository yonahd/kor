package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewServiceCmd returns the command that finds unused services.
func NewServiceCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "service",
		Aliases: []string{"svc", "services"},
		Short:   "Gets unused services",
		Args:    cobra.ExactArgs(0),
		Run:     config.RunUnused(cfg, resources.GetUnusedServices),
	}
}
