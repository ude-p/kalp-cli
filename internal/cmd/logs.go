package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	apiclient "github.com/ude-p/kalp-cli/internal/client"
	"github.com/ude-p/kalp-cli/internal/loki"
)

const (
	defaultLogTail  = 200
	maxLogTail      = 1000
	defaultLogSince = time.Hour
)

type logOptions struct {
	Component string
	Workload  string
	Build     string
	Since     string
	Tail      int
}

type logRecord struct {
	Timestamp string            `json:"timestamp"`
	Stream    string            `json:"stream,omitempty"`
	Line      string            `json:"line"`
	Labels    map[string]string `json:"labels,omitempty"`
	BuildID   string            `json:"buildId,omitempty"`
}

func newLogsCommand(opts *kubeOptions) *cobra.Command {
	var logOpts logOptions

	cmd := &cobra.Command{
		Use:   "logs <namespace> <application>",
		Short: "Fetch application logs",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runLogs(cmd.Context(), cmd, opts, args[0], args[1], logOpts)
		},
	}

	cmd.Flags().StringVar(&logOpts.Component, "component", "workload", "log component: workload or build")
	cmd.Flags().StringVar(&logOpts.Workload, "workload", "", "workload name")
	cmd.Flags().StringVar(&logOpts.Build, "build", "", "build ID or latest")
	cmd.Flags().StringVar(&logOpts.Since, "since", "", "log time range")
	cmd.Flags().IntVar(&logOpts.Tail, "tail", 0, "maximum number of log lines")
	return cmd
}

func runLogs(ctx context.Context, cmd *cobra.Command, opts *kubeOptions, namespace, application string, logOpts logOptions) error {
	component := strings.TrimSpace(logOpts.Component)
	if component == "" {
		component = "workload"
	}
	if component != "workload" && component != "build" {
		return fmt.Errorf("component must be workload or build")
	}

	now := time.Now()
	start, err := parseLogSince(logOpts.Since, now)
	if err != nil {
		return err
	}
	tail, err := parseLogTail(logOpts.Tail)
	if err != nil {
		return err
	}

	buildHash, err := applicationBuildHash(ctx, opts, namespace, application)
	if err != nil {
		return err
	}

	labelFilters := []string{
		fmt.Sprintf("namespace=%s", strconv.Quote(namespace)),
		fmt.Sprintf("application=%s", strconv.Quote(application)),
		fmt.Sprintf("component=%s", strconv.Quote(component)),
	}
	var buildID string
	if component == "workload" {
		if workload := strings.TrimSpace(logOpts.Workload); workload != "" {
			labelFilters = append(labelFilters, fmt.Sprintf("workload=%s", strconv.Quote(workload)))
		}
	} else {
		build := strings.TrimSpace(logOpts.Build)
		if build == "" || build == "latest" {
			if buildHash == "" {
				return fmt.Errorf("no successful build")
			}
			buildID = buildIDFromHash(buildHash)
		} else {
			buildID = build
			if len(buildID) > 16 {
				buildID = buildIDFromHash(buildID)
			}
		}
	}

	logql := "{" + strings.Join(labelFilters, ", ") + "}"
	if buildID != "" {
		logql += " | build_id=" + strconv.Quote(buildID)
	}

	kube, err := apiclient.KubeClient(opts.kubeconfig, opts.context)
	if err != nil {
		return err
	}
	entries, err := loki.NewClient(kube).QueryRange(ctx, logql, start, now, tail)
	if err != nil {
		return err
	}

	encoder := json.NewEncoder(cmd.OutOrStdout())
	for _, entry := range entries {
		stream, line := normalizeLogLine(entry.Line)
		labels := make(map[string]string, len(entry.Labels))
		for key, value := range entry.Labels {
			if value != "" {
				labels[key] = value
			}
		}
		if err := encoder.Encode(logRecord{
			Timestamp: entry.Timestamp.Format(time.RFC3339Nano),
			Stream:    stream,
			Line:      line,
			Labels:    labels,
			BuildID:   buildID,
		}); err != nil {
			return err
		}
	}
	return nil
}

func applicationBuildHash(ctx context.Context, opts *kubeOptions, namespace, name string) (string, error) {
	dynamic, err := apiclient.DynamicClient(opts.kubeconfig, opts.context)
	if err != nil {
		return "", err
	}
	app, err := dynamic.Resource(applicationResource).Namespace(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return "", fmt.Errorf("application not found")
		}
		return "", fmt.Errorf("get application: %w", err)
	}
	buildHash, _, err := unstructured.NestedString(app.Object, "status", "buildHash")
	if err != nil {
		return "", fmt.Errorf("read application build hash: %w", err)
	}
	return buildHash, nil
}

func parseLogSince(value string, now time.Time) (time.Time, error) {
	if value == "" {
		return now.Add(-defaultLogSince), nil
	}
	if duration, err := time.ParseDuration(value); err == nil {
		if duration <= 0 {
			return time.Time{}, fmt.Errorf("since must be positive")
		}
		return now.Add(-duration), nil
	}
	if timestamp, err := time.Parse(time.RFC3339, value); err == nil {
		return timestamp, nil
	}
	return time.Time{}, fmt.Errorf("invalid since value")
}

func parseLogTail(value int) (int, error) {
	if value == 0 {
		return defaultLogTail, nil
	}
	if value < 0 {
		return 0, fmt.Errorf("invalid tail value")
	}
	if value > maxLogTail {
		value = maxLogTail
	}
	return value, nil
}

func buildIDFromHash(buildHash string) string {
	if len(buildHash) > 16 {
		return buildHash[:16]
	}
	return buildHash
}

func normalizeLogLine(raw string) (string, string) {
	var record struct {
		Log    string `json:"log"`
		Stream string `json:"stream"`
	}
	if err := json.Unmarshal([]byte(raw), &record); err == nil && record.Log != "" {
		return record.Stream, record.Log
	}
	return "", raw
}
