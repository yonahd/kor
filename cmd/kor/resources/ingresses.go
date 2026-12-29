package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewIngressCmd returns the command that finds unused ingresses.
func NewIngressCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "ingress",
		Aliases: []string{"ing", "ingresses"},
		Short:   "Gets unused ingresses",
		Args:    cobra.ExactArgs(0),
		Run:     config.RunUnused(cfg, resources.GetUnusedIngresses),
	}
}
