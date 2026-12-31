package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewSecretCmd returns the command that finds unused Secrets.
func NewSecretCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "secret",
		Aliases: []string{"secrets"},
		Short:   "Gets unused Secrets",
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedSecrets),
	}
}
