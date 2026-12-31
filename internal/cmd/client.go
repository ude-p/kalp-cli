package cmd

import "github.com/spf13/cobra"

type kubeOptions struct {
	kubeconfig string
	context    string
}

func (o *kubeOptions) addFlags(cmd *cobra.Command) {
	flags := cmd.PersistentFlags()
	flags.StringVar(&o.kubeconfig, "kubeconfig", "", "path to kubeconfig")
	flags.StringVar(&o.context, "context", "", "kubeconfig context")
}
