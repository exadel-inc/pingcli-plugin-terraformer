package pingone

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// customDomainData mirrors the PingOne custom domain REST response. Field names
// match the source_path values in custom_domain.yaml.
type customDomainData struct {
	Id          string `json:"id"`
	DomainName  string `json:"domainName"`
	Environment struct {
		Id string `json:"id"`
	} `json:"environment"`
}

type customDomainPage struct {
	Embedded struct {
		CustomDomains []*customDomainData `json:"customDomains"`
	} `json:"_embedded"`
	Links struct {
		Next *struct {
			Href string `json:"href"`
		} `json:"next"`
	} `json:"_links"`
}

func init() {
	registerResource("pingone_custom_domain", resourceHandler{
		list: listCustomDomains,
		get:  getCustomDomain,
	})
}

// The custom domain handlers call the PingOne REST API directly because
// pingone-go-client v0.13.x does not ship a CustomDomainsApi. Switch to
// CustomDomainsApi.ReadAllDomains / ReadOneDomain once the SDK exposes them.

func listCustomDomains(ctx context.Context, c *Client, _ string) ([]interface{}, error) {
	cfg := c.apiClient.GetConfig()
	base, err := cfg.ServerURLWithContext(ctx, "")
	if err != nil {
		return nil, fmt.Errorf("list custom domains: resolve server URL: %w", err)
	}
	domains, err := fetchCustomDomains(ctx, cfg.HTTPClient, base, c.environmentID.String())
	if err != nil {
		return nil, fmt.Errorf("list custom domains: %w", err)
	}
	return domains, nil
}

func getCustomDomain(ctx context.Context, c *Client, _ string, resourceID string) (interface{}, error) {
	cfg := c.apiClient.GetConfig()
	base, err := cfg.ServerURLWithContext(ctx, "")
	if err != nil {
		return nil, fmt.Errorf("get custom domain: resolve server URL: %w", err)
	}
	var domain customDomainData
	reqURL := fmt.Sprintf("%s/environments/%s/customDomains/%s", base, c.environmentID, resourceID)
	if err := getCustomDomainJSON(ctx, cfg.HTTPClient, reqURL, &domain); err != nil {
		return nil, fmt.Errorf("get custom domain %s: %w", resourceID, err)
	}
	return &domain, nil
}

// fetchCustomDomains lists all custom domains of an environment, following the
// _links.next cursor until the last page.
func fetchCustomDomains(ctx context.Context, httpClient *http.Client, baseURL, environmentID string) ([]interface{}, error) {
	var out []interface{}
	reqURL := fmt.Sprintf("%s/environments/%s/customDomains", baseURL, environmentID)
	for reqURL != "" {
		var page customDomainPage
		if err := getCustomDomainJSON(ctx, httpClient, reqURL, &page); err != nil {
			return nil, err
		}
		for _, d := range page.Embedded.CustomDomains {
			out = append(out, d)
		}
		reqURL = ""
		if page.Links.Next != nil {
			reqURL = page.Links.Next.Href
		}
	}
	return out, nil
}

func getCustomDomainJSON(ctx context.Context, httpClient *http.Client, reqURL string, dst interface{}) error {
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
	if err := json.Unmarshal(body, dst); err != nil {
		return fmt.Errorf("parse response: %w", err)
	}
	return nil
}
