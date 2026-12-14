package pingone

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// pingone_rate_limit_configuration is served by raw HTTP because
// pingone-go-client v0.13.x has no RateLimitingApi. Switch to the SDK's
// ReadAllRateLimitConfigurations / ReadOneRateLimitConfiguration once it ships them.
func init() {
	registerResource("pingone_rate_limit_configuration", resourceHandler{
		list: listRateLimitConfigurations,
		get:  getRateLimitConfiguration,
	})
}

// rateLimitConfiguration mirrors the /rateLimitIpConfigs response body.
type rateLimitConfiguration struct {
	Id    string `json:"id"`
	Type  string `json:"type"`
	Value string `json:"value"`
}

type rateLimitConfigurationPage struct {
	Embedded struct {
		RateLimitIpConfigs []rateLimitConfiguration `json:"rateLimitIpConfigs"`
	} `json:"_embedded"`
	Links struct {
		Next *struct {
			Href string `json:"href"`
		} `json:"next"`
	} `json:"_links"`
}

func rateLimitConfigurationsURL(c *Client) string {
	cfg := c.apiClient.GetConfig()
	scheme := cfg.Scheme
	if scheme == "" {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/v1/environments/%s/rateLimitIpConfigs", scheme, cfg.Host, c.environmentID)
}

func listRateLimitConfigurations(ctx context.Context, c *Client, _ string) ([]interface{}, error) {
	return fetchRateLimitConfigurations(ctx, rateLimitConfigurationsURL(c), c.apiClient.GetConfig().HTTPClient)
}

func getRateLimitConfiguration(ctx context.Context, c *Client, _ string, resourceID string) (interface{}, error) {
	reqURL := rateLimitConfigurationsURL(c) + "/" + url.PathEscape(resourceID)
	var out rateLimitConfiguration
	if err := getRateLimitJSON(ctx, c.apiClient.GetConfig().HTTPClient, reqURL, &out); err != nil {
		return nil, fmt.Errorf("get rate limit configuration: %w", err)
	}
	return &out, nil
}

// fetchRateLimitConfigurations follows _links.next until the cursor is exhausted.
func fetchRateLimitConfigurations(ctx context.Context, reqURL string, httpClient *http.Client) ([]interface{}, error) {
	var result []interface{}
	for reqURL != "" {
		var page rateLimitConfigurationPage
		if err := getRateLimitJSON(ctx, httpClient, reqURL, &page); err != nil {
			return nil, fmt.Errorf("list rate limit configurations: %w", err)
		}
		for i := range page.Embedded.RateLimitIpConfigs {
			result = append(result, &page.Embedded.RateLimitIpConfigs[i])
		}
		reqURL = ""
		if page.Links.Next != nil {
			reqURL = page.Links.Next.Href
		}
	}
	return result, nil
}

func getRateLimitJSON(ctx context.Context, httpClient *http.Client, reqURL string, out interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("execute request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d: %s", resp.StatusCode, string(body))
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("parse response: %w", err)
	}
	return nil
}
