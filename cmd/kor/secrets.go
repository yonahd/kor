package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewSecretCmd returns the command that finds unused secrets.
func NewSecretCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "secret",
		Aliases: []string{"secrets"},
		Short:   "Gets unused secrets",
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedSecrets),
	}
}
