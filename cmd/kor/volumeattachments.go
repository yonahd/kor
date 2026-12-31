package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kor"
)

// NewVolumeAttachmentCmd returns the command that finds unused VolumeAttachments.
func NewVolumeAttachmentCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     "volumeattachment",
		Aliases: []string{"volumeattachments"},
		Short:   "Gets unused VolumeAttachments",
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedVolumeAttachments),
	}
}
