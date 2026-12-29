package cmd

import (
	"io"

	"github.com/spf13/cobra"

	apiclient "github.com/ude-p/kalp-cli/internal/client"
)

func newLogsCommand(opts *apiOptions) *cobra.Command {
	var logOpts apiclient.LogOptions

	cmd := &cobra.Command{
		Use:   "logs <namespace> <application>",
		Short: "Fetch application logs",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			api, err := opts.newClient(args[0])
			if err != nil {
				return err
			}
			body, err := api.Logs(cmd.Context(), args[0], args[1], logOpts)
			if err != nil {
				return err
			}
			defer body.Close()
			_, err = io.Copy(cmd.OutOrStdout(), body)
			return err
		},
	}

	cmd.Flags().StringVar(&logOpts.Component, "component", "workload", "log component: workload or build")
	cmd.Flags().StringVar(&logOpts.Workload, "workload", "", "workload name")
	cmd.Flags().StringVar(&logOpts.Build, "build", "", "build ID or latest")
	cmd.Flags().StringVar(&logOpts.Since, "since", "", "log time range")
	cmd.Flags().IntVar(&logOpts.Tail, "tail", 0, "maximum number of log lines")
	return cmd
}
