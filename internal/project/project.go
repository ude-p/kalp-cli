package project

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

const (
	Path        = ".kalp/kalp.yaml"
	SecretsPath = ".kalp/secrets.enc.yaml"
)

type App struct {
	Workload  map[string]Workload    `yaml:"workload"`
	Volume    map[string]string      `yaml:"volume,omitempty"`
	Config    map[string]Config      `yaml:"config,omitempty"`
	Overrides map[string]Environment `yaml:"overrides,omitempty"`
}

type Workload struct {
	Type     *WorkloadType     `yaml:"type,omitempty"`
	Image    *string           `yaml:"image,omitempty"`
	Replicas *int              `yaml:"replicas,omitempty"`
	CPU      *string           `yaml:"cpu,omitempty"`
	Memory   *string           `yaml:"memory,omitempty"`
	Ports    []int             `yaml:"ports,omitempty"`
	Env      map[string]string `yaml:"env,omitempty"`
	Config   []string          `yaml:"config,omitempty"`
	Command  []string          `yaml:"command,omitempty"`
	Args     []string          `yaml:"args,omitempty"`
	Mounts   map[string]string `yaml:"mounts,omitempty"`
	Secrets  []string          `yaml:"secrets,omitempty"`
	Routes   []Route           `yaml:"routes,omitempty"`
}

type WorkloadType string

const (
	DeploymentWorkload  WorkloadType = "deployment"
	StatefulSetWorkload WorkloadType = "stateful"
	JobWorkload         WorkloadType = "job"
)

type Environment struct {
	Workload map[string]Workload `yaml:"workload,omitempty"`
	Volume   map[string]string   `yaml:"volume,omitempty"`
	Config   map[string]Config   `yaml:"config,omitempty"`
}

type Config map[string]string

type Route struct {
	Host  string   `yaml:"host"`
	Port  int      `yaml:"port"`
	Paths []string `yaml:"paths,omitempty"`
	TLS   bool     `yaml:"tls,omitempty"`
}

func Load(path string) (*App, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &App{Workload: map[string]Workload{}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	app := &App{}
	if len(bytes.TrimSpace(data)) > 0 {
		decoder := yaml.NewDecoder(bytes.NewReader(data))
		decoder.KnownFields(true)

		if err := decoder.Decode(app); err != nil {
			return nil, fmt.Errorf("decode %s: %w", path, err)
		}
		if err := decoder.Decode(new(App)); !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("decode %s: expected a single document", path)
		}
	}

	if app.Workload == nil {
		app.Workload = map[string]Workload{}
	}

	return app, nil
}

func Save(path string, app *App) error {
	var buf bytes.Buffer
	encoder := yaml.NewEncoder(&buf)
	encoder.SetIndent(2)

	if err := encoder.Encode(app); err != nil {
		return fmt.Errorf("encode %s: %w", path, err)
	}
	if err := encoder.Close(); err != nil {
		return fmt.Errorf("encode %s: %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create directory for %s: %w", path, err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	return nil
}
