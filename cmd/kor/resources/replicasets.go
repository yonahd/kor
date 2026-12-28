package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewReplicaSetCmd returns the command that finds unused replicaSets.
func NewReplicaSetCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "replicaset",
		Aliases: []string{"rs", "replicasets"},
		Short:   "Gets unused replicaSets",
		Args:    cobra.ExactArgs(0),
		Run:     config.RunUnused(cfg, resources.GetUnusedReplicaSets),
	}
}
