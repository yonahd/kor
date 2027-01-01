package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewIngressClassCmd returns the command that finds unused IngressClasses.
func NewIngressClassCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.IngressClass.CommandName(),
		Aliases: kinds.IngressClass.CommandAliases(),
		Short:   "Gets unused " + kinds.IngressClass.DisplayPlural(),
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedIngressClasses),
	}
}
