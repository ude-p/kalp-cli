package loki

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"time"

	"k8s.io/client-go/kubernetes"
)

const (
	Namespace   = "logging"
	ServiceName = "loki"
	ServicePort = "3100"
)

type Client struct {
	kube kubernetes.Interface
}

type Entry struct {
	Timestamp time.Time
	Line      string
	Labels    map[string]string
}

func NewClient(kube kubernetes.Interface) *Client {
	return &Client{kube: kube}
}

func (c *Client) QueryRange(ctx context.Context, query string, start, end time.Time, limit int) ([]Entry, error) {
	params := map[string]string{
		"query":     query,
		"start":     strconv.FormatInt(start.UnixNano(), 10),
		"end":       strconv.FormatInt(end.UnixNano(), 10),
		"limit":     strconv.Itoa(limit),
		"direction": "backward",
	}

	body, err := c.kube.CoreV1().Services(Namespace).
		ProxyGet("http", ServiceName, ServicePort, "/loki/api/v1/query_range", params).
		DoRaw(ctx)
	if err != nil {
		return nil, fmt.Errorf("query loki: %w", err)
	}

	var payload struct {
		Status string `json:"status"`
		Data   struct {
			Result []struct {
				Stream map[string]string `json:"stream"`
				Values [][]string        `json:"values"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("decode loki response: %w", err)
	}
	if payload.Status != "success" {
		return nil, fmt.Errorf("loki query status %q", payload.Status)
	}

	var entries []Entry
	for _, result := range payload.Data.Result {
		for _, value := range result.Values {
			if len(value) < 2 {
				continue
			}
			ns, err := strconv.ParseInt(value[0], 10, 64)
			if err != nil {
				return nil, fmt.Errorf("parse loki timestamp %q: %w", value[0], err)
			}
			entries = append(entries, Entry{
				Timestamp: time.Unix(0, ns).UTC(),
				Line:      value[1],
				Labels:    result.Stream,
			})
		}
	}

	slices.SortFunc(entries, func(a, b Entry) int {
		if a.Timestamp.Before(b.Timestamp) {
			return -1
		}
		if a.Timestamp.After(b.Timestamp) {
			return 1
		}
		return 0
	})
	return entries, nil
}
