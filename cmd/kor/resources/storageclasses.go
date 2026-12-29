package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
	"github.com/yonahd/kor/pkg/kor/resources"
)

// NewStorageClassCmd returns the command that finds unused storageClasses.
func NewStorageClassCmd(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:     "storageclass",
		Aliases: []string{"sc", "storageclassses"},
		Short:   "Gets unused storageClasses",
		Args:    cobra.NoArgs,
		Run:     config.RunUnused(cfg, resources.GetUnusedStorageClasses),
	}
}
