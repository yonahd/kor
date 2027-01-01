package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewServiceCmd returns the command that finds unused Services.
func NewServiceCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.Service.CommandName(),
		Aliases: kinds.Service.CommandAliases(),
		Short:   "Gets unused " + kinds.Service.DisplayPlural(),
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedServices),
	}
}
