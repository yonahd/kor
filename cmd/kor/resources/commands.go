package resources

import (
	"github.com/spf13/cobra"

	"github.com/yonahd/kor/cmd/kor/config"
)

// Commands returns the subcommands that find unused built-in Kubernetes resources.
func Commands(cfg *config.Config) []*cobra.Command {
	return []*cobra.Command{
		NewClusterRoleBindingCmd(cfg),
		NewClusterRoleCmd(cfg),
		NewConfigMapCmd(cfg),
		NewCrdCmd(cfg),
		NewDaemonSetCmd(cfg),
		NewDeploymentCmd(cfg),
		NewHpaCmd(cfg),
		NewIngressCmd(cfg),
		NewJobCmd(cfg),
		NewNetworkPolicyCmd(cfg),
		NewNodeCmd(cfg),
		NewPdbCmd(cfg),
		NewPodCmd(cfg),
		NewPriorityClassCmd(cfg),
		NewPvCmd(cfg),
		NewPvcCmd(cfg),
		NewReplicaSetCmd(cfg),
		NewRoleBindingCmd(cfg),
		NewRoleCmd(cfg),
		NewSecretCmd(cfg),
		NewServiceAccountCmd(cfg),
		NewServiceCmd(cfg),
		NewStatefulSetCmd(cfg),
		NewStorageClassCmd(cfg),
		NewVolumeAttachmentCmd(cfg),
	}
}
