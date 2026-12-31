package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewStorageClassCmd returns the command that finds unused StorageClasses.
func NewStorageClassCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "storageclass",
		Aliases: []string{"sc", "storageclasses"},
		Short:   "Gets unused StorageClasses",
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedStorageClasses),
	}
}
