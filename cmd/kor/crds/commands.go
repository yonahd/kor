package crds

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
)

// Commands returns the subcommands that find unused CRD-backed resources.
func Commands(cfg *config.Config) []*cobra.Command {
	return []*cobra.Command{
		NewServiceMonitorCmd(cfg),
	}
}
