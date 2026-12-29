package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewStorageClassCmd returns the command that finds unused storageClasses.
func NewStorageClassCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "storageclass",
		Aliases: []string{"sc", "storageclassses"},
		Short:   "Gets unused storageClasses",
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedStorageClasses),
	}
}
