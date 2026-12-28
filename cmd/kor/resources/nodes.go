package resources

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/core"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewNodeCmd returns the command that finds unused nodes.
func NewNodeCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "node",
		Aliases: []string{"nodes"},
		Short:   "Gets unused nodes",
		Args:    cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			clientset := core.GetKubeClient(cfg.Kubeconfig)

			response, err := resources.GetUnusedNodes(&cfg.FilterOptions, clientset, cfg.OutputFormat, cfg.Opts)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return
			}
			cfg.PrintResponse(response, nil)
		},
	}
}
