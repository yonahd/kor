package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewIngressCmd returns the command that finds unused Ingresses.
func NewIngressCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "ingress",
		Aliases: []string{"ing", "ingresses"},
		Short:   "Gets unused Ingresses",
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedIngresses),
	}
}
