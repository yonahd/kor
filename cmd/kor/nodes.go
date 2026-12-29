package kor

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
	"github.com/yonahd/kor/pkg/utils"
)

var nodeCmd = &cobra.Command{
	Use:     "node",
	Aliases: []string{"nodes"},
	Short:   "Gets unused nodes",
	Args:    cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		clientset := kor.GetKubeClient(kubeconfig)

		if response, err := kor.GetUnusedNodes(filterOptions, clientset, outputFormat, opts); err != nil {
			fmt.Fprintln(os.Stderr, err)
		} else {
			utils.PrintLogo(outputFormat, opts.ClusterName)
			fmt.Println(response)
		}
	},
}

func init() {
	rootCmd.AddCommand(nodeCmd)
}
