package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ude-p/kalp-cli/internal/application"
	"github.com/ude-p/kalp-cli/internal/project"
	sopsenc "github.com/ude-p/kalp-cli/internal/sops"
)

type sopsOptions struct {
	api         *apiOptions
	environment string
}

func newSopsCommand(apiOpts *apiOptions) *cobra.Command {
	opts := &sopsOptions{api: apiOpts}

	cmd := &cobra.Command{
		Use:   "sops",
		Short: "Manage encrypted application secrets",
	}
	cmd.PersistentFlags().StringVar(&opts.environment, "environment", "default", "environment name")
	cmd.AddCommand(newSopsKeyCommand(opts))
	cmd.AddCommand(newSopsEditCommand(opts))
	return cmd
}

func (o *sopsOptions) application() (string, application.Application, error) {
	url, err := gitRepositoryURL()
	if err != nil {
		return "", application.Application{}, err
	}
	app, err := application.New(application.Options{
		RepositoryURL: url,
		Environment:   o.environment,
	})
	if err != nil {
		return "", application.Application{}, err
	}
	return url, app, nil
}

func newSopsKeyCommand(opts *sopsOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "key",
		Short: "Fetch the application encryption public key",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			url, app, err := opts.application()
			if err != nil {
				return err
			}
			if err := ensureEnvironment(cmd.Context(), opts.api, url, opts.environment); err != nil {
				return err
			}
			api, err := opts.api.newBootstrapClient()
			if err != nil {
				return err
			}
			key, err := api.Key(cmd.Context(), app.Metadata.Name, app.Spec.Environment)
			if err != nil {
				return err
			}
			if strings.TrimSpace(key.PublicKey) == "" {
				return errors.New("kalp API returned an empty public key")
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), key.PublicKey)
			return err
		},
	}
}

func newSopsEditCommand(opts *sopsOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "edit",
		Short: "Decrypt, edit, and re-encrypt application secrets",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			editor := strings.TrimSpace(os.Getenv("EDITOR"))
			if editor == "" {
				return errors.New("EDITOR is not set")
			}

			url, app, err := opts.application()
			if err != nil {
				return err
			}
			if err := ensureEnvironment(cmd.Context(), opts.api, url, opts.environment); err != nil {
				return err
			}

			bootstrap, err := opts.api.newBootstrapClient()
			if err != nil {
				return err
			}
			key, err := bootstrap.Key(cmd.Context(), app.Metadata.Name, app.Spec.Environment)
			if err != nil {
				return err
			}
			if strings.TrimSpace(key.PublicKey) == "" {
				return errors.New("kalp API returned an empty public key")
			}

			var plaintext []byte
			encrypted, err := os.ReadFile(project.SecretsPath)
			if err == nil {
				api, err := opts.api.newClient(app.Metadata.Namespace)
				if err != nil {
					return err
				}
				plaintext, err = api.DecryptSecrets(cmd.Context(), app.Metadata.Namespace, app.Metadata.Name, encrypted)
				if err != nil {
					return err
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("read %s: %w", project.SecretsPath, err)
			}

			temp, err := os.CreateTemp("", "kalp-secrets-*.yaml")
			if err != nil {
				return fmt.Errorf("create temporary secrets file: %w", err)
			}
			tempPath := temp.Name()
			defer os.Remove(tempPath)
			if _, err := temp.Write(plaintext); err != nil {
				temp.Close()
				return fmt.Errorf("write temporary secrets file: %w", err)
			}
			if err := temp.Close(); err != nil {
				return fmt.Errorf("close temporary secrets file: %w", err)
			}

			editorCmd := exec.Command("sh", "-c", editor+` "$1"`, "sh", tempPath)
			editorCmd.Stdin = os.Stdin
			editorCmd.Stdout = os.Stdout
			editorCmd.Stderr = os.Stderr
			if err := editorCmd.Run(); err != nil {
				return fmt.Errorf("edit secrets: %w", err)
			}

			updated, err := os.ReadFile(tempPath)
			if err != nil {
				return fmt.Errorf("read edited secrets: %w", err)
			}
			if bytes.Equal(updated, plaintext) {
				return nil
			}

			encrypted, err = sopsenc.EncryptYAML(updated, key.PublicKey, project.SecretsPath)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(project.SecretsPath), 0o755); err != nil {
				return fmt.Errorf("create secrets directory: %w", err)
			}
			if err := os.WriteFile(project.SecretsPath, encrypted, 0o644); err != nil {
				return fmt.Errorf("write %s: %w", project.SecretsPath, err)
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Updated %s\n", project.SecretsPath)
			return err
		},
	}
}
