package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewConfigMapCmd returns the command that finds unused ConfigMaps.
func NewConfigMapCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.ConfigMap.CommandName(),
		Aliases: kinds.ConfigMap.CommandAliases(),
		Short:   "Gets unused " + kinds.ConfigMap.DisplayPlural(),
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedConfigMaps),
	}
}
