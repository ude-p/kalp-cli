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
)

//go:embed scripts/*.sh.tmpl
var scripts embed.FS

type CreateOptions struct {
	Name              string
	VM                string
	SSHKey            string
	SSHPort           int
	KubernetesMinor   string
	KubeconfigPath    string
	ControllerImage   string
	Email             string
}

type sshTarget struct {
	user string
	host string
}

func Create(ctx context.Context, opts CreateOptions, stdout, stderr io.Writer) error {
	if strings.TrimSpace(opts.Name) == "" {
		return fmt.Errorf("cluster name is required")
	}
	target, err := parseTarget(opts.VM)
	if err != nil {
		return err
	}
	if opts.SSHPort == 0 {
		opts.SSHPort = 22
	}
	if strings.TrimSpace(opts.KubernetesMinor) == "" {
		opts.KubernetesMinor = "v1.38"
	}
	if strings.TrimSpace(opts.ControllerImage) == "" {
		opts.ControllerImage = "ghcr.io/ude-p/kalp-controller:latest"
	}
	if strings.TrimSpace(opts.Email) == "" {
		opts.Email = "kalp@kalp.dev"
	}

	runner := &sshRunner{
		target: target,
		port:   opts.SSHPort,
		key:    opts.SSHKey,
		stderr: stderr,
	}

	prepareData := map[string]string{
		"KubernetesMinor": opts.KubernetesMinor,
	}
	prepareScript, err := renderScript("scripts/prepare.sh.tmpl", prepareData)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "[kalp] preparing Ubuntu host %s@%s\n", target.user, target.host)
	if err := runner.Run(ctx, "sudo bash -s", prepareScript, stdout); err != nil {
		return fmt.Errorf("prepare host: %w", err)
	}

	platformData := map[string]string{
		"ControllerImage": opts.ControllerImage,
		"Email":           opts.Email,
	}
	platformScript, err := renderScript("scripts/platform.sh.tmpl", platformData)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "[kalp] installing platform components\n")
	if err := runner.Run(ctx, "sudo bash -s", platformScript, stdout); err != nil {
		return fmt.Errorf("install platform components: %w", err)
	}

	fmt.Fprintf(stdout, "[kalp] fetching kubeconfig\n")
	kubeconfig, err := runner.Output(ctx, "sudo cat /etc/kubernetes/admin.conf")
	if err != nil {
		return fmt.Errorf("fetch kubeconfig: %w", err)
	}
	if len(bytes.TrimSpace(kubeconfig)) == 0 {
		return fmt.Errorf("fetch kubeconfig: empty kubeconfig")
	}

	kubeconfigPath := strings.TrimSpace(opts.KubeconfigPath)
	if kubeconfigPath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("resolve home directory: %w", err)
		}
		kubeconfigPath = filepath.Join(home, ".kube", "kalp-"+opts.Name+".conf")
	}
	if err := os.MkdirAll(filepath.Dir(kubeconfigPath), 0o700); err != nil {
		return fmt.Errorf("create kubeconfig directory: %w", err)
	}
	if err := os.WriteFile(kubeconfigPath, kubeconfig, 0o600); err != nil {
		return fmt.Errorf("write kubeconfig: %w", err)
	}

	fmt.Fprintf(stdout, "[kalp] cluster %q is ready\n", opts.Name)
	fmt.Fprintf(stdout, "export KUBECONFIG=%s\n", kubeconfigPath)
	return nil
}

func parseTarget(value string) (sshTarget, error) {
	user, host, ok := strings.Cut(strings.TrimSpace(value), "@")
	if !ok || user == "" || host == "" {
		return sshTarget{}, fmt.Errorf("invalid VM %q: use USER@HOST", value)
	}
	return sshTarget{user: user, host: host}, nil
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
