package cmd

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/ude-p/kalp-cli/internal/application"
	"github.com/ude-p/kalp-cli/internal/applicationkey"
	apiclient "github.com/ude-p/kalp-cli/internal/client"
)

func ensureApplicationKey(ctx context.Context, opts *kubeOptions, app application.Application) (string, error) {
	kube, err := apiclient.DynamicClient(opts.kubeconfig, opts.context)
	if err != nil {
		return "", err
	}
	return applicationkey.Ensure(ctx, kube, app.Metadata.Name, app.Spec.Environment)
}

func gitRepositoryURL() (string, error) {
	out, err := exec.Command("git", "config", "--get", "remote.origin.url").Output()
	if err != nil {
		return "", fmt.Errorf("read git remote origin: %w", err)
	}
	value := strings.TrimSpace(string(out))
	if value == "" {
		return "", fmt.Errorf("git remote origin is not set")
	}
	return value, nil
}
