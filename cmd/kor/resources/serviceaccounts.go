package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewServiceAccountCmd returns the command that finds unused service accounts.
func NewServiceAccountCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "serviceaccount",
		Aliases: []string{"sa", "serviceaccounts"},
		Short:   "Gets unused service accounts",
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedServiceAccounts),
	}
}
