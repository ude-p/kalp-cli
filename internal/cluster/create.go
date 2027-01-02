package cluster

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"text/template"

	"github.com/ude-p/kalp-cli/internal/progress"
)

//go:embed scripts/*.sh.tmpl
var scripts embed.FS

type CreateOptions struct {
	Name            string
	Host            string
	SSHKey          string
	SSHPort         int
	KubernetesMinor string
	ControllerImage string
}

type sshTarget struct {
	user string
	host string
}

func Create(ctx context.Context, opts CreateOptions, stdout, stderr io.Writer) error {
	if strings.TrimSpace(opts.Name) == "" {
		return fmt.Errorf("cluster name is required")
	}
	user, host, ok := strings.Cut(strings.TrimSpace(opts.Host), "@")
	if !ok || user == "" || host == "" {
		return fmt.Errorf("invalid host %q: use USER@HOST", opts.Host)
	}
	target := sshTarget{user: user, host: host}
	if opts.SSHPort == 0 {
		opts.SSHPort = 22
	}
	if strings.TrimSpace(opts.KubernetesMinor) == "" {
		opts.KubernetesMinor = "v1.38"
	}
	if strings.TrimSpace(opts.ControllerImage) == "" {
		opts.ControllerImage = "ghcr.io/ude-p/kalp-controller:latest"
	}

	runner := &sshRunner{
		target: target,
		port:   opts.SSHPort,
		key:    opts.SSHKey,
		stderr: stderr,
	}

	type stage struct {
		name   string
		script string
		data   map[string]string
	}
	stages := []stage{
		{
			name:   "Prepare host",
			script: "scripts/prepare.sh.tmpl",
			data:   map[string]string{"KubernetesMinor": opts.KubernetesMinor},
		},
		{name: "Initialize Kubernetes", script: "scripts/kubernetes.sh.tmpl"},
		{name: "Install Flux", script: "scripts/flux.sh.tmpl"},
		{name: "Install Traefik", script: "scripts/traefik.sh.tmpl"},
		{name: "Install cert-manager", script: "scripts/certmanager.sh.tmpl"},
		{name: "Install Longhorn", script: "scripts/longhorn.sh.tmpl"},
		{
			name:   "Install Kalp",
			script: "scripts/kalp.sh.tmpl",
			data:   map[string]string{"ControllerImage": opts.ControllerImage},
		},
		{name: "Install logging", script: "scripts/logging.sh.tmpl"},
	}

	tracker := progress.New(stdout, len(stages)+1)
	for _, stage := range stages {
		if err := tracker.Run(stage.name, func() error {
			script, err := renderScript(stage.script, stage.data)
			if err != nil {
				return err
			}
			if err := runner.Run(ctx, "sudo bash -s", script, stdout); err != nil {
				return fmt.Errorf("%s: %w", stage.name, err)
			}
			return nil
		}); err != nil {
			return err
		}
	}

	var kubeconfigPath string
	if err := tracker.Run("Write kubeconfig", func() error {
		var err error
		kubeconfigPath, err = writeKubeconfig(ctx, runner, opts.Name)
		return err
	}); err != nil {
		return err
	}

	fmt.Fprintf(stdout, "\ncluster %q is ready\nexport KUBECONFIG=%s\n", opts.Name, kubeconfigPath)
	return nil
}

func writeKubeconfig(ctx context.Context, runner *sshRunner, name string) (string, error) {
	kubeconfig, err := runner.Output(ctx, "sudo cat /etc/kubernetes/admin.conf")
	if err != nil {
		return "", fmt.Errorf("fetch kubeconfig: %w", err)
	}
	if len(bytes.TrimSpace(kubeconfig)) == 0 {
		return "", fmt.Errorf("fetch kubeconfig: empty kubeconfig")
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	kubeconfigPath := filepath.Join(home, ".kube", name+".conf")
	if err := os.MkdirAll(filepath.Dir(kubeconfigPath), 0o700); err != nil {
		return "", fmt.Errorf("create kubeconfig directory: %w", err)
	}
	if err := os.WriteFile(kubeconfigPath, kubeconfig, 0o600); err != nil {
		return "", fmt.Errorf("write kubeconfig: %w", err)
	}
	return kubeconfigPath, nil
}

func renderScript(path string, data map[string]string) (string, error) {
	content, err := scripts.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read script %s: %w", path, err)
	}
	parsed, err := template.New(path).Parse(string(content))
	if err != nil {
		return "", fmt.Errorf("parse script %s: %w", path, err)
	}
	var buf bytes.Buffer
	if err := parsed.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("render script %s: %w", path, err)
	}
	return buf.String(), nil
}

type sshRunner struct {
	target sshTarget
	port   int
	key    string
	stderr io.Writer
}

func (r *sshRunner) args(remoteCommand string) []string {
	args := []string{
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "ConnectTimeout=15",
	}
	if r.port != 22 {
		args = append(args, "-p", strconv.Itoa(r.port))
	}
	if strings.TrimSpace(r.key) != "" {
		args = append(args, "-i", r.key)
	}
	args = append(args, r.target.user+"@"+r.target.host, remoteCommand)
	return args
}

func (r *sshRunner) Run(ctx context.Context, remoteCommand, input string, stdout io.Writer) error {
	cmd := exec.CommandContext(ctx, "ssh", r.args(remoteCommand)...)
	cmd.Stdin = strings.NewReader(input)
	cmd.Stdout = stdout
	cmd.Stderr = r.stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ssh %s@%s: %w", r.target.user, r.target.host, err)
	}
	return nil
}

func (r *sshRunner) Output(ctx context.Context, remoteCommand string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "ssh", r.args(remoteCommand)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		message := strings.TrimSpace(stderr.String())
		if message != "" {
			return nil, fmt.Errorf("%w: %s", err, message)
		}
		return nil, err
	}
	return stdout.Bytes(), nil
}
