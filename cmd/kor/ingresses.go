package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewIngressCmd returns the command that finds unused Ingresses.
func NewIngressCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.Ingress.CommandName(),
		Aliases: kinds.Ingress.CommandAliases(),
		Short:   "Gets unused " + kinds.Ingress.DisplayPlural(),
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedIngresses),
	}
}
