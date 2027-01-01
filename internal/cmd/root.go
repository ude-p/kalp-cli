package cmd

import "github.com/spf13/cobra"

func Execute() error {
	opts := &kubeOptions{}

	root := &cobra.Command{
		Use:          "kalp",
		Short:        "Kalp command-line interface",
		SilenceUsage: true,
	}
	root.CompletionOptions.DisableDefaultCmd = true
	opts.addFlags(root)

	root.AddCommand(newSetCommand(opts))
	root.AddCommand(newApplyCommand(opts))
	root.AddCommand(newClusterCommand(opts))
	root.AddCommand(newLogsCommand(opts))
	root.AddCommand(newSopsCommand(opts))
	root.AddCommand(newMCPCommand(opts))

	return root.Execute()
}
