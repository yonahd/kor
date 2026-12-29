package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewVolumeAttachmentCmd returns the command that finds unused volumeattachments.
func NewVolumeAttachmentCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "volumeattachment",
		Aliases: []string{"volumeattachments"},
		Short:   "Gets unused volumeattachments",
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedVolumeAttachments),
	}
}
