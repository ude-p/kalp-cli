package application

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

const (
	APIVersion = "kalp.io/v1alpha1"
	Kind       = "Application"
)

type Application struct {
	APIVersion string   `yaml:"apiVersion" json:"apiVersion"`
	Kind       string   `yaml:"kind" json:"kind"`
	Metadata   Metadata `yaml:"metadata" json:"metadata"`
	Spec       Spec     `yaml:"spec" json:"spec"`
}

type Metadata struct {
	Name      string `yaml:"name" json:"name"`
	Namespace string `yaml:"namespace" json:"namespace"`
}

type Spec struct {
	Repository  Repository `yaml:"repository" json:"repository"`
	Registry    string     `yaml:"registry" json:"registry"`
	Environment string     `yaml:"environment,omitempty" json:"environment,omitempty"`
}

type Repository struct {
	URL       string `yaml:"url" json:"url"`
	Branch    string `yaml:"branch" json:"branch"`
	SecretRef string `yaml:"secretRef,omitempty" json:"secretRef,omitempty"`
}

type Options struct {
	RepositoryURL string
	Branch        string
	SecretRef     string
	Registry      string
	Environment   string
}

func New(opts Options) (Application, error) {
	repoURL := strings.TrimSpace(opts.RepositoryURL)
	if repoURL == "" {
		return Application{}, errors.New("--url is required")
	}

	name, err := repositoryName(repoURL)
	if err != nil {
		return Application{}, err
	}

	branch := strings.TrimSpace(opts.Branch)
	if branch == "" {
		branch = "main"
	}

	environment := strings.TrimSpace(opts.Environment)
	if environment == "" {
		environment = "default"
	}
	namespace := name + "-" + environment

	return Application{
		APIVersion: APIVersion,
		Kind:       Kind,
		Metadata: Metadata{
			Name:      name,
			Namespace: namespace,
		},
		Spec: Spec{
			Repository: Repository{
				URL:       repoURL,
				Branch:    branch,
				SecretRef: opts.SecretRef,
			},
			Registry:    opts.Registry,
			Environment: environment,
		},
	}, nil
}

func repositoryName(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if rest, ok := strings.CutPrefix(value, "git@"); ok {
		host, path, ok := strings.Cut(rest, ":")
		if !ok {
			return "", fmt.Errorf("invalid repository URL %q", raw)
		}
		value = "https://" + host + "/" + path
	}

	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" {
		parsed, err = url.Parse("https://" + value)
	}
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("invalid repository URL %q", raw)
	}

	path := strings.TrimSuffix(strings.TrimSuffix(parsed.Path, "/"), ".git")
	name := path
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}

	name = sanitizeName(name)
	if name == "" {
		return "", fmt.Errorf("repository URL %q has no repository name", raw)
	}
	return name, nil
}

func sanitizeName(value string) string {
	var b strings.Builder
	lastHyphen := false
	for _, r := range strings.ToLower(value) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastHyphen = false
			continue
		}
		if b.Len() > 0 && !lastHyphen {
			b.WriteByte('-')
			lastHyphen = true
		}
	}
	return strings.Trim(b.String(), "-")
}
