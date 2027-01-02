package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"

	"github.com/ude-p/kalp-cli/internal/application"
	"github.com/ude-p/kalp-cli/internal/project"
)

type applyToolArgs struct {
	URL         string `json:"url" jsonschema:"repository URL"`
	Branch      string `json:"branch,omitempty" jsonschema:"repository branch, defaults to main"`
	SecretRef   string `json:"secretRef,omitempty" jsonschema:"repository Secret name"`
	Registry    string `json:"registry,omitempty" jsonschema:"container registry"`
	Environment string `json:"environment,omitempty" jsonschema:"environment name, defaults to default"`
}

type routeToolArgs struct {
	Host  string   `json:"host" jsonschema:"route host"`
	Port  int      `json:"port" jsonschema:"route port"`
	Paths []string `json:"paths,omitempty" jsonschema:"route paths, defaults to /"`
	TLS   bool     `json:"tls,omitempty" jsonschema:"enable controller-managed TLS"`
}

type workloadToolArgs struct {
	Environment string            `json:"environment,omitempty" jsonschema:"environment name, defaults to default"`
	Override    bool              `json:"override,omitempty" jsonschema:"update the environment override instead of the base workload"`
	Name        string            `json:"name" jsonschema:"workload name"`
	Type        *string           `json:"type,omitempty" jsonschema:"workload type: deployment, stateful, or job"`
	Image       *string           `json:"image,omitempty" jsonschema:"container image"`
	Replicas    *int              `json:"replicas,omitempty" jsonschema:"replica count"`
	CPU         *string           `json:"cpu,omitempty" jsonschema:"CPU quantity"`
	Memory      *string           `json:"memory,omitempty" jsonschema:"memory quantity"`
	Ports       []int             `json:"ports,omitempty" jsonschema:"container ports"`
	Env         map[string]string `json:"env,omitempty" jsonschema:"environment variables to merge"`
	Config      []string          `json:"config,omitempty" jsonschema:"ConfigMap names"`
	Secrets     []string          `json:"secrets,omitempty" jsonschema:"Secret group names"`
	Mounts      map[string]string `json:"mounts,omitempty" jsonschema:"volume mounts from volume name to path"`
	Routes      []routeToolArgs   `json:"routes,omitempty" jsonschema:"ingress routes"`
	Command     []string          `json:"command,omitempty" jsonschema:"container command"`
	Args        []string          `json:"args,omitempty" jsonschema:"container arguments"`
}

type volumeToolArgs struct {
	Environment string `json:"environment,omitempty" jsonschema:"environment name, defaults to default"`
	Override    bool   `json:"override,omitempty" jsonschema:"update the environment override instead of the base volume"`
	Name        string `json:"name" jsonschema:"volume name"`
	Size        string `json:"size" jsonschema:"volume size"`
}

type configToolArgs struct {
	Environment string            `json:"environment,omitempty" jsonschema:"environment name, defaults to default"`
	Override    bool              `json:"override,omitempty" jsonschema:"update the environment override instead of the base config"`
	Name        string            `json:"name" jsonschema:"config group name"`
	Values      map[string]string `json:"values" jsonschema:"config key-value pairs to merge"`
}

func newMCPCommand(kubeOpts *kubeOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "mcp",
		Short: "Run the Kalp MCP server on stdio",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			server := mcp.NewServer(&mcp.Implementation{
				Name:    "kalp",
				Version: "0.1.0",
			}, nil)
			registerMCPTools(server, kubeOpts)
			return server.Run(cmd.Context(), &mcp.StdioTransport{})
		},
	}
}

func registerMCPTools(server *mcp.Server, kubeOpts *kubeOptions) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "apply_application",
		Description: "Apply a Kalp Application resource to Kubernetes. Ensures the ApplicationKey and namespace exist.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args applyToolArgs) (*mcp.CallToolResult, any, error) {
		app, err := applyApplication(ctx, kubeOpts, application.Options{
			RepositoryURL: args.URL,
			Branch:        args.Branch,
			SecretRef:     args.SecretRef,
			Registry:      args.Registry,
			Environment:   args.Environment,
		}, nil)
		if err != nil {
			return nil, nil, err
		}
		return textResult(fmt.Sprintf("Applied Application %s/%s", app.Metadata.Namespace, app.Metadata.Name)), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "set_workload",
		Description: "Set workload fields in .kalp/kalp.yaml. Set override to true to update an environment override.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args workloadToolArgs) (*mcp.CallToolResult, any, error) {
		environment := defaultEnvironment(args.Environment)
		patch := workloadPatch{
			Image:    args.Image,
			Replicas: args.Replicas,
			CPU:      args.CPU,
			Memory:   args.Memory,
			Ports:    args.Ports,
			Env:      args.Env,
			Config:   args.Config,
			Secrets:  args.Secrets,
			Mounts:   args.Mounts,
			Command:  args.Command,
			Args:     args.Args,
		}
		if args.Type != nil {
			value := project.WorkloadType(*args.Type)
			patch.Type = &value
		}
		if args.Routes != nil {
			patch.Routes = make([]project.Route, len(args.Routes))
			for i, route := range args.Routes {
				patch.Routes[i] = project.Route{
					Host:  route.Host,
					Port:  route.Port,
					Paths: route.Paths,
					TLS:   route.TLS,
				}
			}
		}

		setOpts := &setOptions{kube: kubeOpts, environment: environment}
		if err := updateWorkload(ctx, setOpts, args.Name, patch, args.Override); err != nil {
			return nil, nil, err
		}
		if args.Override {
			return textResult(fmt.Sprintf("Updated override %s workload %s in %s", environment, args.Name, project.Path)), nil, nil
		}
		return textResult(fmt.Sprintf("Updated workload %s in %s", args.Name, project.Path)), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "set_volume",
		Description: "Set a volume in .kalp/kalp.yaml. Set override to true to update an environment override.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args volumeToolArgs) (*mcp.CallToolResult, any, error) {
		environment := defaultEnvironment(args.Environment)
		setOpts := &setOptions{kube: kubeOpts, environment: environment}
		if err := updateVolume(ctx, setOpts, args.Name, args.Size, args.Override); err != nil {
			return nil, nil, err
		}
		if args.Override {
			return textResult(fmt.Sprintf("Updated override %s volume %s in %s", environment, args.Name, project.Path)), nil, nil
		}
		return textResult(fmt.Sprintf("Updated volume %s in %s", args.Name, project.Path)), nil, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "set_config",
		Description: "Set configuration values in .kalp/kalp.yaml. Set override to true to update an environment override.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, args configToolArgs) (*mcp.CallToolResult, any, error) {
		environment := defaultEnvironment(args.Environment)
		setOpts := &setOptions{kube: kubeOpts, environment: environment}
		if err := updateConfig(ctx, setOpts, args.Name, args.Values, args.Override); err != nil {
			return nil, nil, err
		}
		if args.Override {
			return textResult(fmt.Sprintf("Updated override %s config %s in %s", environment, args.Name, project.Path)), nil, nil
		}
		return textResult(fmt.Sprintf("Updated config %s in %s", args.Name, project.Path)), nil, nil
	})
}

func defaultEnvironment(value string) string {
	environment := strings.TrimSpace(value)
	if environment == "" {
		return "default"
	}
	return environment
}

func textResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: text},
		},
	}
}
