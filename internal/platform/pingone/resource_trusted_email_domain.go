package pingone

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// The Trusted Email Domains API is called over raw HTTP because pingone-go-client
// (v0.13.x) ships no TrustedEmailDomainsApi. Revert to the SDK once it exposes
// ReadAllTrustedEmailDomains / ReadOneTrustedEmailDomain.

// trustedEmailDomain mirrors the PingOne emailDomains resource; field names are
// the source_path values in trusted_email_domain.yaml.
type trustedEmailDomain struct {
	Id          string `json:"id"`
	DomainName  string `json:"domainName"`
	Environment struct {
		Id string `json:"id"`
	} `json:"environment"`
}

type trustedEmailDomainPage struct {
	Embedded struct {
		EmailDomains []trustedEmailDomain `json:"emailDomains"`
	} `json:"_embedded"`
	Links struct {
		Next *struct {
			Href string `json:"href"`
		} `json:"next"`
	} `json:"_links"`
}

func init() {
	registerResource("pingone_trusted_email_domain", resourceHandler{
		list: listTrustedEmailDomains,
		get:  getTrustedEmailDomain,
	})
}

func emailDomainsURL(c *Client) string {
	cfg := c.apiClient.GetConfig()
	scheme := cfg.Scheme
	if scheme == "" {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/v1/environments/%s/emailDomains", scheme, cfg.Host, c.environmentID)
}

func listTrustedEmailDomains(ctx context.Context, c *Client, _ string) ([]interface{}, error) {
	result, err := fetchTrustedEmailDomains(ctx, c.apiClient.GetConfig().HTTPClient, emailDomainsURL(c))
	if err != nil {
		return nil, fmt.Errorf("list trusted email domains: %w", err)
	}
	return result, nil
}

func getTrustedEmailDomain(ctx context.Context, c *Client, _ string, resourceID string) (interface{}, error) {
	var domain trustedEmailDomain
	if err := getJSON(ctx, c.apiClient.GetConfig().HTTPClient, emailDomainsURL(c)+"/"+resourceID, &domain); err != nil {
		return nil, fmt.Errorf("get trusted email domain: %w", err)
	}
	return &domain, nil
}

// fetchTrustedEmailDomains follows the cursor-style _links.next.href chain
// starting at reqURL and returns every domain found.
func fetchTrustedEmailDomains(ctx context.Context, httpClient *http.Client, reqURL string) ([]interface{}, error) {
	var result []interface{}
	for reqURL != "" {
		var page trustedEmailDomainPage
		if err := getJSON(ctx, httpClient, reqURL, &page); err != nil {
			return nil, err
		}
		for i := range page.Embedded.EmailDomains {
			result = append(result, &page.Embedded.EmailDomains[i])
		}
		reqURL = ""
		if page.Links.Next != nil {
			reqURL = page.Links.Next.Href
		}
	}
	return result, nil
}

func getJSON(ctx context.Context, httpClient *http.Client, reqURL string, out interface{}) error {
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
