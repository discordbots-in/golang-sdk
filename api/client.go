// Package api provides the shared HTTP transport, configuration, models, and
// error types for DiscordBots.in clients.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	DefaultBaseURL        = "https://api.discordbots.in"
	DefaultMonitorBaseURL = "https://bot-monitor.discordbots.in"
	defaultUserAgent      = "discordbots-golang-sdk"
)

const maxResponseBytes = 8 << 20

type Config struct {
	APIKey string
	// ResourceID overrides the default listing bound to the key.
	ResourceID string
	// BaseURL overrides DefaultBaseURL and must use HTTPS.
	BaseURL string
	// MonitorBaseURL overrides DefaultMonitorBaseURL and must use HTTPS.
	MonitorBaseURL string
	// HTTPClient is shallow-copied with redirects disabled so credentials are not leaked.
	HTTPClient *http.Client
	// UseAPIKeyHeader sends X-API-Key instead of Bearer authorization.
	UseAPIKeyHeader bool
}

type Client struct {
	authHeader string
	authValue  string
	baseURL    string
	httpClient *http.Client
}

func validAPIKey(key string) bool {
	if strings.TrimSpace(key) == "" {
		return false
	}
	for i := 0; i < len(key); i++ {
		if key[i] <= 0x20 || key[i] == 0x7f {
			return false
		}
	}
	return true
}

func New(config Config, root string) (*Client, error) {
	if !validAPIKey(config.APIKey) {
		return nil, errors.New("discordbots: a valid API key is required")
	}
	base := config.BaseURL
	if base == "" {
		base = DefaultBaseURL
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errors.New("discordbots: base URL must be HTTPS with no credentials, query, or fragment")
	}
	resource := root
	if config.ResourceID != "" {
		id, err := IDSegment(config.ResourceID)
		if err != nil {
			return nil, err
		}
		resource += "/" + id
	}
	httpClient := http.Client{Timeout: 15 * time.Second}
	if config.HTTPClient != nil {
		httpClient = *config.HTTPClient
	}
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	authHeader, authValue := "Authorization", "Bearer "+config.APIKey
	if config.UseAPIKeyHeader {
		authHeader, authValue = "X-API-Key", config.APIKey
	}
	return &Client{
		authHeader: authHeader,
		authValue:  authValue,
		baseURL:    strings.TrimRight(u.String(), "/") + resource,
		httpClient: &httpClient,
	}, nil
}

func IDSegment(id string) (string, error) {
	if id == "" || id == "." || id == ".." || strings.ContainsAny(id, "/\\") || strings.TrimSpace(id) != id {
		return "", errors.New("discordbots: invalid resource or Discord ID")
	}
	return url.PathEscape(id), nil
}

func sendRequest(ctx context.Context, c *Client, method, path string, input any) (*http.Response, []byte, error) {
	var body io.Reader
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return nil, nil, fmt.Errorf("discordbots: encode request: %w", err)
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return nil, nil, fmt.Errorf("discordbots: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", defaultUserAgent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set(c.authHeader, c.authValue)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("discordbots: send request: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, nil, fmt.Errorf("discordbots: read response: %w", err)
	}
	if len(data) > maxResponseBytes {
		return nil, nil, errors.New("discordbots: response exceeds size limit")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, nil, parseAPIError(resp, data)
	}
	return resp, data, nil
}

func Request[T any](ctx context.Context, c *Client, method, path string, input any) (T, error) {
	var result T
	resp, data, err := sendRequest(ctx, c, method, path, input)
	if err != nil {
		return result, err
	}
	var envelope struct {
		Success bool `json:"success"`
		Data    *T   `json:"data"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return result, fmt.Errorf("discordbots: decode response: %w", err)
	}
	if !envelope.Success {
		return result, parseAPIError(resp, data)
	}
	if envelope.Data == nil {
		return result, errors.New("discordbots: response is missing data")
	}
	return *envelope.Data, nil
}

// RequestDirect decodes endpoints that return JSON directly (or wrapped in the
// standard {success, data} envelope).
func RequestDirect[T any](ctx context.Context, c *Client, method, path string, input any) (T, error) {
	var result T
	resp, data, err := sendRequest(ctx, c, method, path, input)
	if err != nil {
		return result, err
	}
	var envelope struct {
		Success *bool `json:"success"`
		Data    *T    `json:"data"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return result, fmt.Errorf("discordbots: decode response: %w", err)
	}
	if envelope.Success != nil {
		if !*envelope.Success {
			return result, parseAPIError(resp, data)
		}
		if envelope.Data != nil {
			return *envelope.Data, nil
		}
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return result, fmt.Errorf("discordbots: decode response: %w", err)
	}
	return result, nil
}
