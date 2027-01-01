package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/ude-p/kalp-cli/internal/cluster"
)

func newClusterCommand(kubeOpts *kubeOptions) *cobra.Command {
	root := &cobra.Command{
		Use:   "cluster",
		Short: "Create and manage Kubernetes clusters",
	}

	createOpts := cluster.CreateOptions{
		SSHPort:         22,
		KubernetesMinor: "v1.38",
		ControllerImage: "ghcr.io/ude-p/kalp-controller:latest",
		Email:           "kalp@kalp.dev",
	}

	create := &cobra.Command{
		Use:   "create <name>",
		Short: "Create a single-node Kubernetes cluster and install the Kalp platform",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if createOpts.VM == "" {
				return fmt.Errorf("--vm is required")
			}
			createOpts.Name = args[0]
			createOpts.KubeconfigPath = kubeOpts.kubeconfig
			return cluster.Create(cmd.Context(), createOpts, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	create.Flags().StringVar(&createOpts.VM, "vm", "", "target Ubuntu VM over SSH as USER@HOST")
	create.Flags().StringVar(&createOpts.SSHKey, "ssh-key", "", "SSH private key path")
	create.Flags().IntVar(&createOpts.SSHPort, "ssh-port", 22, "SSH port")
	create.Flags().StringVar(&createOpts.KubernetesMinor, "kubernetes-minor", "v1.38", "Kubernetes minor version repository")

	root.AddCommand(create)
	return root
}
