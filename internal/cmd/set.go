package cmd

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ude-p/kalp-cli/internal/application"
	"github.com/ude-p/kalp-cli/internal/project"
)

type workloadOptions struct {
	workloadType string
	image        string
	replicas     int
	cpu          string
	memory       string
	ports        []int
	envs         []string
	configs      []string
	secrets      []string
	mounts       []string
	routes       []string
	commands     []string
	args         []string
}

type setOptions struct {
	kube        *kubeOptions
	environment string
}

func (o *setOptions) ensure(ctx context.Context) error {
	url, err := gitRepositoryURL()
	if err != nil {
		return err
	}
	app, err := application.New(application.Options{
		RepositoryURL: url,
		Environment:   o.environment,
	})
	if err != nil {
		return err
	}
	_, err = ensureApplicationKey(ctx, o.kube, app)
	return err
}

func newSetCommand(kubeOpts *kubeOptions) *cobra.Command {
	opts := &workloadOptions{}
	setOpts := &setOptions{kube: kubeOpts}

	cmd := &cobra.Command{
		Use:   "set <workload>",
		Short: "Set values in .kalp/kalp.yaml",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			return setWorkload(cmd, opts, args[0], setOpts)
		},
	}

	cmd.PersistentFlags().StringVar(&setOpts.environment, "environment", "default", "environment name")
	opts.addFlags(cmd)
	cmd.AddCommand(newWorkloadCommand(setOpts))
	cmd.AddCommand(newVolumeCommand(setOpts))
	cmd.AddCommand(newConfigCommand(setOpts))
	cmd.AddCommand(newOverrideCommand(setOpts))

	return cmd
}

func newWorkloadCommand(setOpts *setOptions) *cobra.Command {
	opts := &workloadOptions{}
	var name string

	cmd := &cobra.Command{
		Use:   "workload",
		Short: "Set workload fields in .kalp/kalp.yaml",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(name) == "" {
				return errors.New("--name is required")
			}
			return setWorkload(cmd, opts, name, setOpts)
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "workload name")
	opts.addFlags(cmd)

	return cmd
}

func newVolumeCommand(setOpts *setOptions) *cobra.Command {
	var (
		name string
		size string
	)

	cmd := &cobra.Command{
		Use:   "volume",
		Short: "Set a volume in .kalp/kalp.yaml",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := updateVolume(cmd.Context(), setOpts, name, size, false); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Updated volume %s in %s\n", name, project.Path)
			return nil
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "volume name")
	cmd.Flags().StringVar(&size, "size", "", "volume size")

	return cmd
}

func newConfigCommand(setOpts *setOptions) *cobra.Command {
	var (
		name   string
		values []string
	)

	cmd := &cobra.Command{
		Use:   "config",
		Short: "Set configuration values in .kalp/kalp.yaml",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			parsed, err := parseValues(values)
			if err != nil {
				return err
			}
			if err := updateConfig(cmd.Context(), setOpts, name, parsed, false); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Updated config %s in %s\n", name, project.Path)
			return nil
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "configuration group name")
	cmd.Flags().StringArrayVar(&values, "value", nil, "configuration KEY=VALUE (repeatable)")

	return cmd
}

func newOverrideCommand(setOpts *setOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "override",
		Short: "Set environment overrides in .kalp/kalp.yaml",
		Args:  cobra.NoArgs,
	}

	cmd.AddCommand(newOverrideWorkloadCommand(setOpts))
	cmd.AddCommand(newOverrideVolumeCommand(setOpts))
	cmd.AddCommand(newOverrideConfigCommand(setOpts))

	return cmd
}

func newOverrideWorkloadCommand(setOpts *setOptions) *cobra.Command {
	opts := &workloadOptions{}
	var name string

	cmd := &cobra.Command{
		Use:   "workload",
		Short: "Set workload overrides in .kalp/kalp.yaml",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			patch, err := opts.patch(cmd)
			if err != nil {
				return err
			}
			if err := updateWorkload(cmd.Context(), setOpts, name, patch, true); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Updated override %s workload %s in %s\n", setOpts.environment, name, project.Path)
			return nil
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "workload name")
	opts.addFlags(cmd)

	return cmd
}

func newOverrideVolumeCommand(setOpts *setOptions) *cobra.Command {
	var (
		name string
		size string
	)

	cmd := &cobra.Command{
		Use:   "volume",
		Short: "Set volume overrides in .kalp/kalp.yaml",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := updateVolume(cmd.Context(), setOpts, name, size, true); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Updated override %s volume %s in %s\n", setOpts.environment, name, project.Path)
			return nil
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "volume name")
	cmd.Flags().StringVar(&size, "size", "", "volume size")

	return cmd
}

func newOverrideConfigCommand(setOpts *setOptions) *cobra.Command {
	var (
		name   string
		values []string
	)

	cmd := &cobra.Command{
		Use:   "config",
		Short: "Set configuration overrides in .kalp/kalp.yaml",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			parsed, err := parseValues(values)
			if err != nil {
				return err
			}
			if err := updateConfig(cmd.Context(), setOpts, name, parsed, true); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Updated override %s config %s in %s\n", setOpts.environment, name, project.Path)
			return nil
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "configuration group name")
	cmd.Flags().StringArrayVar(&values, "value", nil, "configuration KEY=VALUE (repeatable)")

	return cmd
}

func getOverride(app *project.App, environment string) project.Environment {
	if app.Overrides == nil {
		app.Overrides = map[string]project.Environment{}
	}
	return app.Overrides[environment]
}

func setWorkload(cmd *cobra.Command, opts *workloadOptions, name string, setOpts *setOptions) error {
	patch, err := opts.patch(cmd)
	if err != nil {
		return err
	}
	if err := updateWorkload(cmd.Context(), setOpts, name, patch, false); err != nil {
		return err
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Updated workload %s in %s\n", name, project.Path)
	return nil
}

type workloadPatch struct {
	Type     *project.WorkloadType
	Image    *string
	Replicas *int
	CPU      *string
	Memory   *string
	Ports    []int
	Env      map[string]string
	Config   []string
	Secrets  []string
	Mounts   map[string]string
	Routes   []project.Route
	Command  []string
	Args     []string
}

func updateWorkload(ctx context.Context, setOpts *setOptions, name string, patch workloadPatch, override bool) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("workload name must not be empty")
	}

	app, err := project.Load(project.Path)
	if err != nil {
		return err
	}

	if override {
		environment := getOverride(app, setOpts.environment)
		if environment.Workload == nil {
			environment.Workload = map[string]project.Workload{}
		}
		workload := environment.Workload[name]
		if err := applyWorkloadPatch(&workload, patch); err != nil {
			return err
		}
		environment.Workload[name] = workload
		app.Overrides[setOpts.environment] = environment
	} else {
		workload := app.Workload[name]
		if err := applyWorkloadPatch(&workload, patch); err != nil {
			return err
		}
		app.Workload[name] = workload
	}

	if err := setOpts.ensure(ctx); err != nil {
		return err
	}
	return project.Save(project.Path, app)
}

func updateVolume(ctx context.Context, setOpts *setOptions, name, size string, override bool) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("volume name is required")
	}
	if strings.TrimSpace(size) == "" {
		return errors.New("volume size is required")
	}

	app, err := project.Load(project.Path)
	if err != nil {
		return err
	}

	if override {
		environment := getOverride(app, setOpts.environment)
		if environment.Volume == nil {
			environment.Volume = map[string]string{}
		}
		environment.Volume[name] = size
		app.Overrides[setOpts.environment] = environment
	} else {
		if app.Volume == nil {
			app.Volume = map[string]string{}
		}
		app.Volume[name] = size
	}

	if err := setOpts.ensure(ctx); err != nil {
		return err
	}
	return project.Save(project.Path, app)
}

func updateConfig(ctx context.Context, setOpts *setOptions, name string, values map[string]string, override bool) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("config name is required")
	}
	if len(values) == 0 {
		return errors.New("at least one config value is required")
	}

	app, err := project.Load(project.Path)
	if err != nil {
		return err
	}

	if override {
		environment := getOverride(app, setOpts.environment)
		if environment.Config == nil {
			environment.Config = map[string]project.Config{}
		}
		group := environment.Config[name]
		if group == nil {
			group = project.Config{}
		}
		for key, value := range values {
			group[key] = value
		}
		environment.Config[name] = group
		app.Overrides[setOpts.environment] = environment
	} else {
		if app.Config == nil {
			app.Config = map[string]project.Config{}
		}
		group := app.Config[name]
		if group == nil {
			group = project.Config{}
		}
		for key, value := range values {
			group[key] = value
		}
		app.Config[name] = group
	}

	if err := setOpts.ensure(ctx); err != nil {
		return err
	}
	return project.Save(project.Path, app)
}

func (o *workloadOptions) addFlags(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.StringVar(&o.workloadType, "type", "", "workload type: deployment, stateful, or job")
	flags.StringVar(&o.image, "image", "", "container image")
	flags.IntVar(&o.replicas, "replicas", 0, "replica count")
	flags.StringVar(&o.cpu, "cpu", "", "CPU quantity")
	flags.StringVar(&o.memory, "memory", "", "memory quantity")
	flags.IntSliceVar(&o.ports, "port", nil, "container port (repeatable)")
	flags.StringArrayVar(&o.envs, "env", nil, "environment variable KEY=VALUE (repeatable)")
	flags.StringArrayVar(&o.configs, "config", nil, "ConfigMap name (repeatable)")
	flags.StringArrayVar(&o.secrets, "secret", nil, "Secret group name (repeatable)")
	flags.StringArrayVar(&o.mounts, "mount", nil, "volume mount NAME=PATH (repeatable)")
	flags.StringArrayVar(&o.routes, "route", nil, "route HOST:PORT[/PATH[,PATH]], https:// enables TLS (repeatable)")
	flags.StringArrayVar(&o.commands, "command", nil, "container command (repeatable)")
	flags.StringArrayVar(&o.args, "arg", nil, "container argument (repeatable)")
}

func (o *workloadOptions) patch(cmd *cobra.Command) (workloadPatch, error) {
	flags := cmd.Flags()
	var patch workloadPatch

	if flags.Changed("type") {
		value := project.WorkloadType(o.workloadType)
		patch.Type = &value
	}
	if flags.Changed("image") {
		value := o.image
		patch.Image = &value
	}
	if flags.Changed("replicas") {
		value := o.replicas
		patch.Replicas = &value
	}
	if flags.Changed("cpu") {
		value := o.cpu
		patch.CPU = &value
	}
	if flags.Changed("memory") {
		value := o.memory
		patch.Memory = &value
	}
	if flags.Changed("port") {
		patch.Ports = append([]int{}, o.ports...)
	}
	if flags.Changed("env") {
		patch.Env = map[string]string{}
		for _, raw := range o.envs {
			key, value, err := parseKeyValue(raw)
			if err != nil {
				return workloadPatch{}, fmt.Errorf("env: %w", err)
			}
			patch.Env[key] = value
		}
	}
	if flags.Changed("config") {
		patch.Config = append([]string{}, o.configs...)
	}
	if flags.Changed("secret") {
		patch.Secrets = append([]string{}, o.secrets...)
	}
	if flags.Changed("mount") {
		patch.Mounts = map[string]string{}
		for _, raw := range o.mounts {
			volume, path, err := parseKeyValue(raw)
			if err != nil {
				return workloadPatch{}, fmt.Errorf("mount: %w", err)
			}
			if path == "" {
				return workloadPatch{}, fmt.Errorf("mount %q: path is required", raw)
			}
			patch.Mounts[volume] = path
		}
	}
	if flags.Changed("route") {
		routes, err := parseRoutes(o.routes)
		if err != nil {
			return workloadPatch{}, err
		}
		patch.Routes = routes
	}
	if flags.Changed("command") {
		patch.Command = append([]string{}, o.commands...)
	}
	if flags.Changed("arg") {
		patch.Args = append([]string{}, o.args...)
	}
	return patch, nil
}

func applyWorkloadPatch(workload *project.Workload, patch workloadPatch) error {
	if patch.Type != nil {
		switch *patch.Type {
		case project.DeploymentWorkload, project.StatefulSetWorkload, project.JobWorkload:
		default:
			return fmt.Errorf("invalid workload type %q: use deployment, stateful, or job", *patch.Type)
		}
		value := *patch.Type
		workload.Type = &value
	}
	if patch.Image != nil {
		value := *patch.Image
		workload.Image = &value
	}
	if patch.Replicas != nil {
		if *patch.Replicas < 0 {
			return errors.New("replicas must not be negative")
		}
		value := *patch.Replicas
		workload.Replicas = &value
	}
	if patch.CPU != nil {
		value := *patch.CPU
		workload.CPU = &value
	}
	if patch.Memory != nil {
		value := *patch.Memory
		workload.Memory = &value
	}
	if patch.Ports != nil {
		workload.Ports = append([]int{}, patch.Ports...)
	}
	if patch.Env != nil {
		if workload.Env == nil {
			workload.Env = map[string]string{}
		}
		for key, value := range patch.Env {
			workload.Env[key] = value
		}
	}
	if patch.Config != nil {
		workload.Config = append([]string{}, patch.Config...)
	}
	if patch.Secrets != nil {
		workload.Secrets = append([]string{}, patch.Secrets...)
	}
	if patch.Mounts != nil {
		if workload.Mounts == nil {
			workload.Mounts = map[string]string{}
		}
		for volume, path := range patch.Mounts {
			workload.Mounts[volume] = path
		}
	}
	if patch.Routes != nil {
		workload.Routes = append([]project.Route{}, patch.Routes...)
	}
	if patch.Command != nil {
		workload.Command = append([]string{}, patch.Command...)
	}
	if patch.Args != nil {
		workload.Args = append([]string{}, patch.Args...)
	}
	return nil
}

func parseValues(values []string) (map[string]string, error) {
	if len(values) == 0 {
		return nil, errors.New("at least one --value is required")
	}
	parsed := make(map[string]string, len(values))
	for _, raw := range values {
		key, value, err := parseKeyValue(raw)
		if err != nil {
			return nil, fmt.Errorf("value: %w", err)
		}
		parsed[key] = value
	}
	return parsed, nil
}

func parseKeyValue(raw string) (string, string, error) {
	key, value, ok := strings.Cut(raw, "=")
	if !ok || key == "" {
		return "", "", fmt.Errorf("expected KEY=VALUE, got %q", raw)
	}
	return key, value, nil
}

func parseRoutes(values []string) ([]project.Route, error) {
	routes := make([]project.Route, 0, len(values))
	for _, raw := range values {
		route, err := parseRoute(raw)
		if err != nil {
			return nil, err
		}
		routes = append(routes, route)
	}
	return routes, nil
}

func parseRoute(raw string) (project.Route, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return project.Route{}, errors.New("route must not be empty")
	}

	hostPort := value
	pathPart := ""
	tls := false
	if strings.Contains(value, "://") {
		parsed, err := url.Parse(value)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return project.Route{}, fmt.Errorf("invalid route %q: use [http|https]://HOST:PORT[/PATH]", raw)
		}
		if parsed.RawQuery != "" || parsed.Fragment != "" {
			return project.Route{}, fmt.Errorf("invalid route %q: query and fragment are not supported", raw)
		}
		hostPort = parsed.Host
		pathPart = parsed.Path
		tls = parsed.Scheme == "https"
	} else if i := strings.Index(value, "/"); i >= 0 {
		hostPort = value[:i]
		pathPart = value[i:]
	}

	host, portText, err := net.SplitHostPort(hostPort)
	if err != nil || host == "" {
		return project.Route{}, fmt.Errorf("invalid route %q: use HOST:PORT[/PATH]", raw)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		return project.Route{}, fmt.Errorf("invalid route port in %q", raw)
	}

	paths := []string{"/"}
	if pathPart != "" {
		paths = strings.Split(pathPart, ",")
	}
	for i, path := range paths {
		path = strings.TrimSpace(path)
		if path == "" || !strings.HasPrefix(path, "/") {
			return project.Route{}, fmt.Errorf("invalid route path %q: must start with /", path)
		}
		paths[i] = path
	}

	return project.Route{
		Host:  host,
		Port:  port,
		Paths: paths,
		TLS:   tls,
	}, nil
}
