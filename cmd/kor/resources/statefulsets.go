package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewStatefulSetCmd returns the command that finds unused statefulSets.
func NewStatefulSetCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "statefulset",
		Aliases: []string{"sts", "statefulsets"},
		Short:   "Gets unused statefulSets",
		Args:    cobra.ExactArgs(0),
		Run:     config.RunUnused(cfg, resources.GetUnusedStatefulSets),
	}
}
