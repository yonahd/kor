package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewSecretCmd returns the command that finds unused Secrets.
func NewSecretCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.Secret.CommandName(),
		Aliases: kinds.Secret.CommandAliases(),
		Short:   "Gets unused " + kinds.Secret.DisplayPlural(),
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedSecrets),
	}
}
