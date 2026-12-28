package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewHpaCmd returns the command that finds unused hpas.
func NewHpaCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "horizontalpodautoscaler",
		Aliases: []string{"hpa", "horizontalpodautoscalers"},
		Short:   "Gets unused hpas",
		Args:    cobra.NoArgs,
		Run:     config.RunUnused(cfg, resources.GetUnusedHpas),
	}
}
