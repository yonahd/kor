package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/utils"
)

// NewVersionCmd returns the command that prints the kor version.
func NewVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print kor version information",
		Args:  cobra.ExactArgs(0),
		Run: func(cmd *cobra.Command, args []string) {
			utils.PrintVersion("")
		},
	}
}
