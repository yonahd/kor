package kor

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/pkg/kinds"
	"github.com/yonahd/kor/pkg/kor"
)

// NewVolumeAttachmentCmd returns the command that finds unused VolumeAttachments.
func NewVolumeAttachmentCmd(cfg *Config) *cobra.Command {
	return &cobra.Command{
		Use:     kinds.VolumeAttachment.CommandName(),
		Aliases: kinds.VolumeAttachment.CommandAliases(),
		Short:   "Gets unused " + kinds.VolumeAttachment.DisplayPlural(),
		Args:    cobra.NoArgs,
		Run:     runUnused(cfg, kor.GetUnusedVolumeAttachments),
	}
}
