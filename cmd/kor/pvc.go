package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewPVCCmd returns the command that finds unused PVCs.
func NewPVCCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "persistentvolumeclaim",
		Aliases: []string{"pvc", "persistentvolumeclaims"},
		Short:   "Gets unused PVCs",
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedPVCs),
	}
}
