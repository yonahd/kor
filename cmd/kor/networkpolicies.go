package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewNetworkPolicyCmd returns the command that finds unused NetworkPolicies.
func NewNetworkPolicyCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.NetworkPolicy.CommandName(),
		Aliases: kinds.NetworkPolicy.CommandAliases(),
		Short:   "Gets unused " + kinds.NetworkPolicy.DisplayPlural(),
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedNetworkPolicies),
	}
}
