package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewStorageClassCmd returns the command that finds unused StorageClasses.
func NewStorageClassCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.StorageClass.CommandName(),
		Aliases: kinds.StorageClass.CommandAliases(),
		Short:   "Gets unused " + kinds.StorageClass.DisplayPlural(),
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedStorageClasses),
	}
}
