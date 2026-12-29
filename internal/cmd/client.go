package cmd

import (
	"errors"
	"os"

	"github.com/spf13/cobra"

	apiclient "github.com/ude-p/kalp-cli/internal/client"
)

const serviceAccountName = "kalp"

type apiOptions struct {
	server     string
	token      string
	kubeconfig string
	context    string
}

func (o *apiOptions) addFlags(cmd *cobra.Command) {
	flags := cmd.PersistentFlags()
	flags.StringVar(&o.server, "server", os.Getenv("KALP_URL"), "Kalp API URL")
	flags.StringVar(&o.token, "token", os.Getenv("KALP_TOKEN"), "bearer token")
	flags.StringVar(&o.kubeconfig, "kubeconfig", "", "path to kubeconfig")
	flags.StringVar(&o.context, "context", "", "kubeconfig context")
}

func (o *apiOptions) newClient(namespace string) (*apiclient.Client, error) {
	return o.newClientWithTokens(apiclient.TokenOptions{
		Token:                   o.token,
		Kubeconfig:              o.kubeconfig,
		Context:                 o.context,
		ServiceAccountName:      serviceAccountName,
		ServiceAccountNamespace: namespace,
	})
}

func (o *apiOptions) newBootstrapClient() (*apiclient.Client, error) {
	return o.newClientWithTokens(apiclient.TokenOptions{
		Token:      o.token,
		Kubeconfig: o.kubeconfig,
		Context:    o.context,
	})
}

func (o *apiOptions) newClientWithTokens(tokenOpts apiclient.TokenOptions) (*apiclient.Client, error) {
	if o.server == "" {
		return nil, errors.New("--server or KALP_URL is required")
	}
	tokens, err := apiclient.NewTokenSource(tokenOpts)
	if err != nil {
		return nil, err
	}
	return apiclient.New(o.server, tokens)
}
