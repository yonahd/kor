package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewHPACmd returns the command that finds unused HPAs.
func NewHPACmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "horizontalpodautoscaler",
		Aliases: []string{"hpa", "horizontalpodautoscalers"},
		Short:   "Gets unused HPAs",
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedHPAs),
	}
}
