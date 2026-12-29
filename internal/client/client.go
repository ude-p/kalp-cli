package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const maxErrorBody = 4096

type Client struct {
	baseURL    string
	httpClient *http.Client
	tokens     *TokenSource
}

type InitResponse struct {
	Namespace string `json:"namespace"`
}

type KeyResponse struct {
	Application string `json:"application"`
	Namespace   string `json:"namespace"`
	PublicKey   string `json:"publicKey"`
}

type LogOptions struct {
	Component string
	Workload  string
	Build     string
	Since     string
	Tail      int
}

func New(baseURL string, tokens *TokenSource) (*Client, error) {
	value := strings.TrimSpace(baseURL)
	if value == "" {
		return nil, errors.New("kalp API URL is required")
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, fmt.Errorf("invalid kalp API URL %q", baseURL)
	}
	if tokens == nil {
		return nil, errors.New("token source is required")
	}
	return &Client{
		baseURL: strings.TrimRight(value, "/"),
		httpClient: &http.Client{
			Timeout: 2 * time.Minute,
		},
		tokens: tokens,
	}, nil
}

func (c *Client) Init(ctx context.Context, application, environment string) (InitResponse, error) {
	path := fmt.Sprintf("/v1/applications/%s/environments/%s/init",
		url.PathEscape(application), url.PathEscape(environment))
	resp, err := c.do(ctx, http.MethodPost, path, nil)
	if err != nil {
		return InitResponse{}, err
	}
	defer resp.Body.Close()

	if err := checkResponse(resp); err != nil {
		return InitResponse{}, err
	}
	var result InitResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return InitResponse{}, fmt.Errorf("decode init response: %w", err)
	}
	return result, nil
}

func (c *Client) Key(ctx context.Context, application, environment string) (KeyResponse, error) {
	path := fmt.Sprintf("/v1/applications/%s/environments/%s/key",
		url.PathEscape(application), url.PathEscape(environment))
	resp, err := c.do(ctx, http.MethodPost, path, nil)
	if err != nil {
		return KeyResponse{}, err
	}
	defer resp.Body.Close()

	if err := checkResponse(resp); err != nil {
		return KeyResponse{}, err
	}
	var result KeyResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return KeyResponse{}, fmt.Errorf("decode key response: %w", err)
	}
	return result, nil
}

func (c *Client) DecryptSecrets(ctx context.Context, namespace, application string, encrypted []byte) ([]byte, error) {
	path := fmt.Sprintf("/v1/namespaces/%s/applications/%s/secrets/decrypt",
		url.PathEscape(namespace), url.PathEscape(application))
	resp, err := c.do(ctx, http.MethodPost, path, encrypted)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if err := checkResponse(resp); err != nil {
		return nil, err
	}
	plaintext, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read decrypt response: %w", err)
	}
	return plaintext, nil
}

func (c *Client) Logs(ctx context.Context, namespace, application string, opts LogOptions) (io.ReadCloser, error) {
	path := fmt.Sprintf("/v1/namespaces/%s/applications/%s/logs",
		url.PathEscape(namespace), url.PathEscape(application))
	query := url.Values{}
	if opts.Component != "" {
		query.Set("component", opts.Component)
	}
	if opts.Workload != "" {
		query.Set("workload", opts.Workload)
	}
	if opts.Build != "" {
		query.Set("build", opts.Build)
	}
	if opts.Since != "" {
		query.Set("since", opts.Since)
	}
	if opts.Tail > 0 {
		query.Set("tail", strconv.Itoa(opts.Tail))
	}
	if encoded := query.Encode(); encoded != "" {
		path += "?" + encoded
	}

	resp, err := c.do(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	if err := checkResponse(resp); err != nil {
		resp.Body.Close()
		return nil, err
	}
	return resp.Body, nil
}

func (c *Client) do(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	token, err := c.tokens.Token(ctx)
	if err != nil {
		return nil, err
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	return c.httpClient.Do(req)
}

func checkResponse(resp *http.Response) error {
	if resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices {
		return nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	message := strings.TrimSpace(string(body))
	if message == "" {
		return fmt.Errorf("kalp API returned %s", resp.Status)
	}
	return fmt.Errorf("kalp API returned %s: %s", resp.Status, message)
}
