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
	"github.com/ude-p/kalp-cli/internal/progress"
	"github.com/ude-p/kalp-cli/internal/project"
)

var applicationResource = schema.GroupVersionResource{
	Group:    "kalp.io",
	Version:  "v1alpha1",
	Resource: "applications",
}

func newApplyCommand(kubeOpts *kubeOptions) *cobra.Command {
	var opts application.Options

	cmd := &cobra.Command{
		Use:   "apply",
		Short: "Apply the Application resource to Kubernetes",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			tracker := progress.New(cmd.OutOrStdout(), 4)
			app, err := applyApplication(cmd.Context(), kubeOpts, opts, tracker)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "\nApplied Application %s/%s\n", app.Metadata.Namespace, app.Metadata.Name)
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

func applyApplication(ctx context.Context, kubeOpts *kubeOptions, opts application.Options, tracker *progress.Tracker) (application.Application, error) {
	environment := strings.TrimSpace(opts.Environment)
	if environment == "" {
		environment = "default"
	}
	opts.Environment = environment

	var app application.Application
	if err := tracker.Run("Validate environment", func() error {
		if environment == "default" {
			return nil
		}
		projectApp, err := project.Load(project.Path)
		if err != nil {
			return err
		}
		if _, ok := projectApp.Overrides[environment]; !ok {
			return fmt.Errorf("environment %q is not defined in %s", environment, project.Path)
		}
		return nil
	}); err != nil {
		return application.Application{}, err
	}

	if err := tracker.Run("Build application", func() error {
		var err error
		app, err = application.New(opts)
		return err
	}); err != nil {
		return application.Application{}, err
	}

	if err := tracker.Run("Ensure application key", func() error {
		_, err := ensureApplicationKey(ctx, kubeOpts, app)
		return err
	}); err != nil {
		return application.Application{}, err
	}

	if err := tracker.Run("Apply application", func() error {
		kube, err := apiclient.DynamicClient(kubeOpts.kubeconfig, kubeOpts.context)
		if err != nil {
			return err
		}
		data, err := json.Marshal(app)
		if err != nil {
			return fmt.Errorf("encode application: %w", err)
		}
		force := true
		_, err = kube.Resource(applicationResource).
			Namespace(app.Metadata.Namespace).
			Patch(ctx, app.Metadata.Name, types.ApplyPatchType, data, metav1.PatchOptions{
				FieldManager: "kalp-cli",
				Force:        &force,
			})
		if err != nil {
			return fmt.Errorf("apply application: %w", err)
		}
		return nil
	}); err != nil {
		return application.Application{}, err
	}
	return app, nil
}
