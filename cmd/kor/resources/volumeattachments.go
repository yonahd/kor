package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewVolumeAttachmentCmd returns the command that finds unused volumeattachments.
func NewVolumeAttachmentCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "volumeattachment",
		Aliases: []string{"volumeattachments"},
		Short:   "Gets unused volumeattachments",
		Args:    cobra.NoArgs,
		Run:     config.RunUnused(cfg, resources.GetUnusedVolumeAttachments),
	}
}
