package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewPvcCmd returns the command that finds unused pvcs.
func NewPvcCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "persistentvolumeclaim",
		Aliases: []string{"pvc", "persistentvolumeclaims"},
		Short:   "Gets unused pvcs",
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedPvcs),
	}
}
