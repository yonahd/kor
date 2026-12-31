package kor

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewNodeCmd returns the command that finds unused Nodes.
func NewNodeCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "node",
		Aliases: []string{"nodes"},
		Short:   "Gets unused Nodes",
		Args:    cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			clientset := kor.GetKubeClient(cfg.Kubeconfig)

			response, err := kor.GetUnusedNodes(&cfg.FilterOptions, clientset, cfg.OutputFormat, cfg.Opts)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return
			}
			cfg.printResponse(response, nil)
		},
	}
}
