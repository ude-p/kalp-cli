package cmd

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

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
	api         *apiOptions
	environment string
}

func (o *setOptions) ensure(ctx context.Context) error {
	url, err := gitRepositoryURL()
	if err != nil {
		return err
	}
	return ensureEnvironment(ctx, o.api, url, o.environment)
}

func newSetCommand(apiOpts *apiOptions) *cobra.Command {
	opts := &workloadOptions{}
	setOpts := &setOptions{api: apiOpts}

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
			if strings.TrimSpace(name) == "" {
				return errors.New("--name is required")
			}
			if strings.TrimSpace(size) == "" {
				return errors.New("--size is required")
			}

			app, err := project.Load(project.Path)
			if err != nil {
				return err
			}
			if app.Volume == nil {
				app.Volume = map[string]string{}
			}
			app.Volume[name] = size
			if err := setOpts.ensure(cmd.Context()); err != nil {
				return err
			}

			if err := project.Save(project.Path, app); err != nil {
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
			if strings.TrimSpace(name) == "" {
				return errors.New("--name is required")
			}
			if len(values) == 0 {
				return errors.New("at least one --value is required")
			}

			app, err := project.Load(project.Path)
			if err != nil {
				return err
			}
			if app.Config == nil {
				app.Config = map[string]project.Config{}
			}

			group := app.Config[name]
			if group == nil {
				group = project.Config{}
			}
			for _, raw := range values {
				key, value, err := parseKeyValue(raw)
				if err != nil {
					return fmt.Errorf("value: %w", err)
				}
				group[key] = value
			}

			app.Config[name] = group
			if err := setOpts.ensure(cmd.Context()); err != nil {
				return err
			}

			if err := project.Save(project.Path, app); err != nil {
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
			if strings.TrimSpace(name) == "" {
				return errors.New("--name is required")
			}

			app, err := project.Load(project.Path)
			if err != nil {
				return err
			}

			override := getOverride(app, setOpts.environment)
			if override.Workload == nil {
				override.Workload = map[string]project.Workload{}
			}
			workload := override.Workload[name]
			if err := opts.apply(cmd, &workload); err != nil {
				return err
			}
			override.Workload[name] = workload
			app.Overrides[setOpts.environment] = override
			if err := setOpts.ensure(cmd.Context()); err != nil {
				return err
			}

			if err := project.Save(project.Path, app); err != nil {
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
			if strings.TrimSpace(name) == "" {
				return errors.New("--name is required")
			}
			if strings.TrimSpace(size) == "" {
				return errors.New("--size is required")
			}

			app, err := project.Load(project.Path)
			if err != nil {
				return err
			}

			override := getOverride(app, setOpts.environment)
			if override.Volume == nil {
				override.Volume = map[string]string{}
			}
			override.Volume[name] = size
			app.Overrides[setOpts.environment] = override
			if err := setOpts.ensure(cmd.Context()); err != nil {
				return err
			}

			if err := project.Save(project.Path, app); err != nil {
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
			if strings.TrimSpace(name) == "" {
				return errors.New("--name is required")
			}
			if len(values) == 0 {
				return errors.New("at least one --value is required")
			}

			app, err := project.Load(project.Path)
			if err != nil {
				return err
			}

			override := getOverride(app, setOpts.environment)
			if override.Config == nil {
				override.Config = map[string]project.Config{}
			}
			group := override.Config[name]
			if group == nil {
				group = project.Config{}
			}
			for _, raw := range values {
				key, value, err := parseKeyValue(raw)
				if err != nil {
					return fmt.Errorf("value: %w", err)
				}
				group[key] = value
			}
			override.Config[name] = group
			app.Overrides[setOpts.environment] = override
			if err := setOpts.ensure(cmd.Context()); err != nil {
				return err
			}

			if err := project.Save(project.Path, app); err != nil {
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
	if strings.TrimSpace(name) == "" {
		return errors.New("workload name must not be empty")
	}

	app, err := project.Load(project.Path)
	if err != nil {
		return err
	}

	workload := app.Workload[name]
	if err := opts.apply(cmd, &workload); err != nil {
		return err
	}

	app.Workload[name] = workload
	if err := setOpts.ensure(cmd.Context()); err != nil {
		return err
	}
	if err := project.Save(project.Path, app); err != nil {
		return err
	}

	fmt.Fprintf(cmd.OutOrStdout(), "Updated workload %s in %s\n", name, project.Path)
	return nil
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
	flags.StringArrayVar(&o.routes, "route", nil, "route HOST:PORT (repeatable)")
	flags.StringArrayVar(&o.commands, "command", nil, "container command (repeatable)")
	flags.StringArrayVar(&o.args, "arg", nil, "container argument (repeatable)")
}

func (o *workloadOptions) apply(cmd *cobra.Command, workload *project.Workload) error {
	flags := cmd.Flags()

	if flags.Changed("type") {
		value := project.WorkloadType(o.workloadType)
		switch value {
		case project.DeploymentWorkload, project.StatefulSetWorkload, project.JobWorkload:
		default:
			return fmt.Errorf("invalid workload type %q: use deployment, stateful, or job", o.workloadType)
		}
		workload.Type = &value
	}
	if flags.Changed("image") {
		value := o.image
		workload.Image = &value
	}
	if flags.Changed("replicas") {
		if o.replicas < 0 {
			return errors.New("replicas must not be negative")
		}
		value := o.replicas
		workload.Replicas = &value
	}
	if flags.Changed("cpu") {
		value := o.cpu
		workload.CPU = &value
	}
	if flags.Changed("memory") {
		value := o.memory
		workload.Memory = &value
	}
	if flags.Changed("port") {
		workload.Ports = append([]int(nil), o.ports...)
	}
	if flags.Changed("env") {
		if workload.Env == nil {
			workload.Env = map[string]string{}
		}
		for _, raw := range o.envs {
			key, value, err := parseKeyValue(raw)
			if err != nil {
				return fmt.Errorf("env: %w", err)
			}
			workload.Env[key] = value
		}
	}
	if flags.Changed("config") {
		workload.Config = append([]string(nil), o.configs...)
	}
	if flags.Changed("secret") {
		workload.Secrets = append([]string(nil), o.secrets...)
	}
	if flags.Changed("mount") {
		if workload.Mounts == nil {
			workload.Mounts = map[string]string{}
		}
		for _, raw := range o.mounts {
			volume, path, err := parseKeyValue(raw)
			if err != nil {
				return fmt.Errorf("mount: %w", err)
			}
			if path == "" {
				return fmt.Errorf("mount %q: path is required", raw)
			}
			workload.Mounts[volume] = path
		}
	}
	if flags.Changed("route") {
		parsedRoutes, err := parseRoutes(o.routes)
		if err != nil {
			return err
		}
		workload.Routes = parsedRoutes
	}
	if flags.Changed("command") {
		workload.Command = append([]string(nil), o.commands...)
	}
	if flags.Changed("arg") {
		workload.Args = append([]string(nil), o.args...)
	}

	return nil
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
		host, portText, err := net.SplitHostPort(raw)
		if err != nil || host == "" {
			return nil, fmt.Errorf("invalid route %q: use HOST:PORT", raw)
		}
		port, err := strconv.Atoi(portText)
		if err != nil {
			return nil, fmt.Errorf("invalid route port in %q", raw)
		}
		routes = append(routes, project.Route{Host: host, Port: port})
	}
	return routes, nil
}
