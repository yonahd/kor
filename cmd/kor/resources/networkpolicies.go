package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewNetworkPolicyCmd returns the command that finds unused networkpolicies.
func NewNetworkPolicyCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "networkpolicy",
		Aliases: []string{"netpol", "networkpolicies"},
		Short:   "Gets unused networkpolicies",
		Args:    cobra.ExactArgs(0),
		Run:     config.RunUnused(cfg, resources.GetUnusedNetworkPolicies),
	}
}
