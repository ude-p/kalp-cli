package cmd

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/ude-p/kalp-cli/internal/application"
	apiclient "github.com/ude-p/kalp-cli/internal/client"
)

func ensureEnvironment(ctx context.Context, apiOpts *apiOptions, repoURL, environment string) error {
	app, err := application.New(application.Options{
		RepositoryURL: repoURL,
		Environment:   environment,
	})
	if err != nil {
		return err
	}

	kube, err := apiclient.KubeClient(apiOpts.kubeconfig, apiOpts.context)
	if err != nil {
		return err
	}

	_, err = kube.CoreV1().Namespaces().Get(ctx, app.Metadata.Namespace, metav1.GetOptions{})
	if err != nil {
		if !apierrors.IsNotFound(err) {
			return fmt.Errorf("get namespace %q: %w", app.Metadata.Namespace, err)
		}
		api, err := apiOpts.newBootstrapClient()
		if err != nil {
			return err
		}
		if _, err := api.Init(ctx, app.Metadata.Name, app.Spec.Environment); err != nil {
			return err
		}
	}

	serviceAccount := &corev1.ServiceAccount{
		ObjectMeta: metav1.ObjectMeta{
			Name:      serviceAccountName,
			Namespace: app.Metadata.Namespace,
		},
	}
	if _, err := kube.CoreV1().ServiceAccounts(app.Metadata.Namespace).Create(ctx, serviceAccount, metav1.CreateOptions{}); err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("ensure service account %q: %w", serviceAccountName, err)
	}
	return nil
}

func gitRepositoryURL() (string, error) {
	out, err := exec.Command("git", "config", "--get", "remote.origin.url").Output()
	if err != nil {
		return "", fmt.Errorf("read git remote origin: %w", err)
	}
	value := strings.TrimSpace(string(out))
	if value == "" {
		return "", errors.New("git remote origin is not set")
	}
	return value, nil
}
