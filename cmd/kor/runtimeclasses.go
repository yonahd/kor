package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewRuntimeClassCmd returns the command that finds unused RuntimeClasses.
func NewRuntimeClassCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.RuntimeClass.CommandName(),
		Aliases: kinds.RuntimeClass.CommandAliases(),
		Short:   "Gets unused " + kinds.RuntimeClass.DisplayPlural(),
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedRuntimeClasses),
	}
}
