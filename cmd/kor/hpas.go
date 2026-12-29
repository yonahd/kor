package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewHpaCmd returns the command that finds unused hpas.
func NewHpaCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "horizontalpodautoscaler",
		Aliases: []string{"hpa", "horizontalpodautoscalers"},
		Short:   "Gets unused hpas",
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedHpas),
	}
}
