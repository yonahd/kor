package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewServiceAccountCmd returns the command that finds unused ServiceAccounts.
func NewServiceAccountCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.ServiceAccount.CommandName(),
		Aliases: kinds.ServiceAccount.CommandAliases(),
		Short:   "Gets unused " + kinds.ServiceAccount.DisplayPlural(),
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedServiceAccounts),
	}
}
