package client

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	authenticationv1 "k8s.io/api/authentication/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/transport"
)

const (
	defaultTokenDuration = time.Hour
	defaultRefreshBefore = 5 * time.Minute
	serviceAccountToken  = "/var/run/secrets/kubernetes.io/serviceaccount/token"
)

type TokenOptions struct {
	Token                   string
	Kubeconfig              string
	Context                 string
	ServiceAccountNamespace string
	ServiceAccountName      string
	TokenDuration           time.Duration
	RefreshBefore           time.Duration
}

type tokenMode int

const (
	modeStatic tokenMode = iota
	modeTokenRequest
	modeFile
	modeKubeExec
)

type TokenSource struct {
	mu            sync.Mutex
	opts          TokenOptions
	mode          tokenMode
	client        *kubernetes.Clientset
	restConfig    *rest.Config
	tokenFile     string
	token         string
	expiresAt     time.Time
	refreshBefore time.Duration
}

func NewTokenSource(opts TokenOptions) (*TokenSource, error) {
	if opts.TokenDuration <= 0 {
		opts.TokenDuration = defaultTokenDuration
	}
	if opts.RefreshBefore <= 0 {
		opts.RefreshBefore = defaultRefreshBefore
	}
	if opts.RefreshBefore >= opts.TokenDuration {
		opts.RefreshBefore = opts.TokenDuration / 2
	}

	source := &TokenSource{
		opts:          opts,
		refreshBefore: opts.RefreshBefore,
	}

	if token := strings.TrimSpace(opts.Token); token != "" {
		source.mode = modeStatic
		source.token = token
		source.expiresAt = jwtExpiry(token)
		return source, nil
	}

	if opts.ServiceAccountName != "" {
		if opts.ServiceAccountNamespace == "" {
			return nil, errors.New("service account namespace is required")
		}
		client, err := KubeClient(opts.Kubeconfig, opts.Context)
		if err != nil {
			return nil, err
		}
		source.mode = modeTokenRequest
		source.client = client
		return source, nil
	}

	if os.Getenv("KUBERNETES_SERVICE_HOST") != "" {
		if _, err := os.Stat(serviceAccountToken); err == nil {
			source.mode = modeFile
			source.tokenFile = serviceAccountToken
			return source, nil
		}
	}

	config, err := loadRestConfig(opts.Kubeconfig, opts.Context)
	if err != nil {
		return nil, err
	}
	if config.BearerToken != "" {
		source.mode = modeStatic
		source.token = config.BearerToken
		source.expiresAt = jwtExpiry(config.BearerToken)
		return source, nil
	}
	if config.BearerTokenFile != "" {
		source.mode = modeFile
		source.tokenFile = config.BearerTokenFile
		return source, nil
	}
	if config.ExecProvider != nil {
		source.mode = modeKubeExec
		source.restConfig = config
		return source, nil
	}
	return nil, errors.New("kubeconfig does not provide a bearer token")
}

func (s *TokenSource) Token(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	switch s.mode {
	case modeStatic:
		if !s.expiresAt.IsZero() && !time.Now().Before(s.expiresAt) {
			return "", errors.New("bearer token has expired")
		}
		return s.token, nil
	case modeFile:
		return s.readTokenFile()
	case modeKubeExec:
		return execToken(ctx, s.restConfig)
	case modeTokenRequest:
		if s.token == "" || s.expiresAt.IsZero() || !time.Now().Add(s.refreshBefore).Before(s.expiresAt) {
			if err := s.requestToken(ctx); err != nil {
				return "", err
			}
		}
		return s.token, nil
	default:
		return "", errors.New("token source is not configured")
	}
}

func (s *TokenSource) requestToken(ctx context.Context) error {
	expirationSeconds := int64(s.opts.TokenDuration / time.Second)
	tokenRequest := &authenticationv1.TokenRequest{
		Spec: authenticationv1.TokenRequestSpec{
			ExpirationSeconds: &expirationSeconds,
		},
	}
	result, err := s.client.CoreV1().
		ServiceAccounts(s.opts.ServiceAccountNamespace).
		CreateToken(ctx, s.opts.ServiceAccountName, tokenRequest, metav1.CreateOptions{})
	if err != nil {
		return fmt.Errorf("request service account token: %w", err)
	}
	if result.Status.Token == "" {
		return errors.New("request service account token: empty token")
	}

	expiresAt := result.Status.ExpirationTimestamp.Time
	if expiresAt.IsZero() {
		expiresAt = jwtExpiry(result.Status.Token)
	}
	if expiresAt.IsZero() {
		expiresAt = time.Now().Add(s.opts.TokenDuration)
	}
	s.token = result.Status.Token
	s.expiresAt = expiresAt
	return nil
}

func (s *TokenSource) readTokenFile() (string, error) {
	data, err := os.ReadFile(s.tokenFile)
	if err != nil {
		return "", fmt.Errorf("read service account token: %w", err)
	}
	token := strings.TrimSpace(string(data))
	if token == "" {
		return "", errors.New("service account token file is empty")
	}
	expiresAt := jwtExpiry(token)
	if !expiresAt.IsZero() && !time.Now().Before(expiresAt) {
		return "", errors.New("service account token has expired")
	}
	return token, nil
}

func KubeClient(kubeconfig, contextName string) (*kubernetes.Clientset, error) {
	config, err := loadRestConfig(kubeconfig, contextName)
	if err != nil {
		return nil, err
	}
	client, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("create kubernetes client: %w", err)
	}
	return client, nil
}

func DynamicClient(kubeconfig, contextName string) (dynamic.Interface, error) {
	config, err := loadRestConfig(kubeconfig, contextName)
	if err != nil {
		return nil, err
	}
	client, err := dynamic.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("create dynamic kubernetes client: %w", err)
	}
	return client, nil
}

func execToken(ctx context.Context, config *rest.Config) (string, error) {
	transportConfig, err := config.TransportConfig()
	if err != nil {
		return "", fmt.Errorf("configure kubeconfig authentication: %w", err)
	}

	var authorization string
	transportConfig.Wrap(func(rt http.RoundTripper) http.RoundTripper {
		return roundTripFunc(func(req *http.Request) (*http.Response, error) {
			resp, err := rt.RoundTrip(req)
			if err == nil {
				authorization = req.Header.Get("Authorization")
			}
			return resp, err
		})
	})

	rt, err := transport.HTTPWrappersForConfig(transportConfig, roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader("")),
			Request:    req,
		}, nil
	}))
	if err != nil {
		return "", fmt.Errorf("configure kubeconfig authentication: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://kubernetes.invalid", nil)
	if err != nil {
		return "", err
	}
	resp, err := rt.RoundTrip(req)
	if err != nil {
		return "", fmt.Errorf("get kubeconfig token: %w", err)
	}
	resp.Body.Close()

	token, ok := strings.CutPrefix(authorization, "Bearer ")
	if !ok || token == "" {
		return "", errors.New("kubeconfig exec plugin did not return a bearer token")
	}
	return token, nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func loadRestConfig(kubeconfig, contextName string) (*rest.Config, error) {
	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
	if kubeconfig != "" {
		loadingRules.ExplicitPath = kubeconfig
	}
	overrides := &clientcmd.ConfigOverrides{}
	if contextName != "" {
		overrides.CurrentContext = contextName
	}
	config, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loadingRules, overrides).ClientConfig()
	if err == nil {
		return config, nil
	}
	if kubeconfig == "" && contextName == "" {
		inCluster, inClusterErr := rest.InClusterConfig()
		if inClusterErr == nil {
			return inCluster, nil
		}
	}
	return nil, fmt.Errorf("load kubeconfig: %w", err)
}

func jwtExpiry(token string) time.Time {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return time.Time{}
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return time.Time{}
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil || claims.Exp == 0 {
		return time.Time{}
	}
	return time.Unix(claims.Exp, 0)
}
