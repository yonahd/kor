package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewNetworkPolicyCmd returns the command that finds unused NetworkPolicies.
func NewNetworkPolicyCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "networkpolicy",
		Aliases: []string{"netpol", "networkpolicies"},
		Short:   "Gets unused NetworkPolicies",
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedNetworkPolicies),
	}
}
