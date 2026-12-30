package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewServiceCmd returns the command that finds unused services.
func NewServiceCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "service",
		Aliases: []string{"svc", "services"},
		Short:   "Gets unused services",
		Args:    cobra.ExactArgs(0),
		Run:     runUnused(cfg, kor.GetUnusedServices),
	}
}
