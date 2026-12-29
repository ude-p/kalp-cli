package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"

	"github.com/ude-p/kalp-cli/internal/application"
	apiclient "github.com/ude-p/kalp-cli/internal/client"
	"github.com/ude-p/kalp-cli/internal/project"
)

var applicationResource = schema.GroupVersionResource{
	Group:    "kalp.io",
	Version:  "v1alpha1",
	Resource: "applications",
}

func newApplyCommand(apiOpts *apiOptions) *cobra.Command {
	var opts application.Options

	cmd := &cobra.Command{
		Use:   "apply",
		Short: "Apply the Application resource to Kubernetes",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			app, err := applyApplication(cmd.Context(), apiOpts, opts)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Applied Application %s/%s\n", app.Metadata.Namespace, app.Metadata.Name)
			return err
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&opts.RepositoryURL, "url", "", "repository URL")
	flags.StringVar(&opts.Branch, "branch", "main", "repository branch")
	flags.StringVar(&opts.SecretRef, "secret-ref", "", "repository Secret name")
	flags.StringVar(&opts.Registry, "registry", "", "container registry")
	flags.StringVar(&opts.Environment, "environment", "default", "environment name")

	return cmd
}

func applyApplication(ctx context.Context, apiOpts *apiOptions, opts application.Options) (application.Application, error) {
	environment := strings.TrimSpace(opts.Environment)
	if environment == "" {
		environment = "default"
	}
	opts.Environment = environment

	if environment != "default" {
		app, err := project.Load(project.Path)
		if err != nil {
			return application.Application{}, err
		}
		if _, ok := app.Overrides[environment]; !ok {
			return application.Application{}, fmt.Errorf("environment %q is not defined in %s", environment, project.Path)
		}
	}

	app, err := application.New(opts)
	if err != nil {
		return application.Application{}, err
	}
	if err := ensureEnvironment(ctx, apiOpts, opts.RepositoryURL, environment); err != nil {
		return application.Application{}, err
	}

	kube, err := apiclient.DynamicClient(apiOpts.kubeconfig, apiOpts.context)
	if err != nil {
		return application.Application{}, err
	}
	data, err := json.Marshal(app)
	if err != nil {
		return application.Application{}, fmt.Errorf("encode application: %w", err)
	}
	force := true
	_, err = kube.Resource(applicationResource).
		Namespace(app.Metadata.Namespace).
		Patch(ctx, app.Metadata.Name, types.ApplyPatchType, data, metav1.PatchOptions{
			FieldManager: "kalp-cli",
			Force:        &force,
		})
	if err != nil {
		return application.Application{}, fmt.Errorf("apply application: %w", err)
	}
	return app, nil
}
