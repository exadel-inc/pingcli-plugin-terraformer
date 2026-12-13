package pingone

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/google/uuid"
)

// customDomainData mirrors the PingOne custom domain resource. pingone-go-client
// v0.13.x has no custom domains API, so it is decoded from the raw REST response.
type customDomainData struct {
	Id          string                  `json:"id"`
	DomainName  string                  `json:"domainName"`
	Environment customDomainEnvironment `json:"environment"`
}

type customDomainEnvironment struct {
	Id string `json:"id"`
}

type customDomainsPage struct {
	Embedded struct {
		CustomDomains []customDomainData `json:"customDomains"`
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

func listCustomDomains(ctx context.Context, c *Client, _ string) ([]interface{}, error) {
	next, err := customDomainsURL(ctx, c, "")
	if err != nil {
		return nil, fmt.Errorf("list custom domains: %w", err)
	}

	var result []interface{}
	for next != "" {
		var page customDomainsPage
		if err := c.getJSON(ctx, next, &page); err != nil {
			return nil, fmt.Errorf("list custom domains: %w", err)
		}
		for i := range page.Embedded.CustomDomains {
			result = append(result, &page.Embedded.CustomDomains[i])
		}
		next = ""
		if page.Links.Next != nil {
			next = page.Links.Next.Href
		}
	}
	return result, nil
}

func getCustomDomain(ctx context.Context, c *Client, _ string, resourceID string) (interface{}, error) {
	domainUUID, err := uuid.Parse(resourceID)
	if err != nil {
		return nil, fmt.Errorf("invalid custom domain ID: %w", err)
	}
	u, err := customDomainsURL(ctx, c, "/"+domainUUID.String())
	if err != nil {
		return nil, fmt.Errorf("get custom domain: %w", err)
	}
	var domain customDomainData
	if err := c.getJSON(ctx, u, &domain); err != nil {
		return nil, fmt.Errorf("get custom domain: %w", err)
	}
	return &domain, nil
}

// customDomainsURL builds the endpoint URL the same way the SDK's generated
// services do: server URL from the configuration, with Host/Scheme overrides.
func customDomainsURL(ctx context.Context, c *Client, suffix string) (string, error) {
	cfg := c.apiClient.GetConfig()
	base, err := cfg.ServerURLWithContext(ctx, "CustomDomainsApiService")
	if err != nil {
		return "", err
	}
	u, err := url.Parse(base + "/environments/" + c.environmentID.String() + "/customDomains" + suffix)
	if err != nil {
		return "", err
	}
	if cfg.Host != "" {
		u.Host = cfg.Host
	}
	if cfg.Scheme != "" {
		u.Scheme = cfg.Scheme
	}
	return u.String(), nil
}

// getJSON performs an authenticated GET with the SDK's HTTP client and decodes
// the JSON response body into out.
func (c *Client) getJSON(ctx context.Context, u string, out interface{}) error {
	cfg := c.apiClient.GetConfig()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", cfg.UserAgent)
	for k, v := range cfg.DefaultHeader {
		req.Header.Set(k, v)
	}

	resp, err := cfg.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("GET %s: %s: %s", req.URL.Path, resp.Status, body)
	}
	return json.Unmarshal(body, out)
}
