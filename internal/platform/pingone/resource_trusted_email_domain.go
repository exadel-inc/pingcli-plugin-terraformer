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

// trustedEmailDomain mirrors the PingOne emailDomains resource. The
// pingone-go-client SDK (through v0.13.x) has no TrustedEmailDomains API, so
// this resource is read over the SDK's authenticated HTTP client directly.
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

func listTrustedEmailDomains(ctx context.Context, c *Client, _ string) ([]interface{}, error) {
	next, err := c.platformURL(ctx, fmt.Sprintf("/environments/%s/emailDomains", c.environmentID))
	if err != nil {
		return nil, fmt.Errorf("list trusted email domains: %w", err)
	}

	var result []interface{}
	for next != "" {
		var page trustedEmailDomainPage
		if err := c.getJSON(ctx, next, &page); err != nil {
			return nil, fmt.Errorf("list trusted email domains: %w", err)
		}
		for i := range page.Embedded.EmailDomains {
			result = append(result, &page.Embedded.EmailDomains[i])
		}
		next = ""
		if page.Links.Next != nil {
			next = page.Links.Next.Href
		}
	}
	return result, nil
}

func getTrustedEmailDomain(ctx context.Context, c *Client, _ string, resourceID string) (interface{}, error) {
	domainID, err := uuid.Parse(resourceID)
	if err != nil {
		return nil, fmt.Errorf("invalid trusted email domain ID: %w", err)
	}
	u, err := c.platformURL(ctx, fmt.Sprintf("/environments/%s/emailDomains/%s", c.environmentID, domainID))
	if err != nil {
		return nil, fmt.Errorf("get trusted email domain: %w", err)
	}
	var domain trustedEmailDomain
	if err := c.getJSON(ctx, u, &domain); err != nil {
		return nil, fmt.Errorf("get trusted email domain: %w", err)
	}
	return &domain, nil
}

// platformURL resolves path against the SDK's server URL, applying the
// regional host the SDK derives from its service configuration.
func (c *Client) platformURL(ctx context.Context, path string) (string, error) {
	cfg := c.apiClient.GetConfig()
	base, err := cfg.ServerURLWithContext(ctx, "")
	if err != nil {
		return "", err
	}
	u, err := url.Parse(base + path)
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

// getJSON performs an authenticated GET with the SDK's HTTP client and decodes the JSON body into out.
func (c *Client) getJSON(ctx context.Context, rawURL string, out interface{}) error {
	cfg := c.apiClient.GetConfig()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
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
		return fmt.Errorf("GET %s: %s: %s", rawURL, resp.Status, body)
	}
	return json.Unmarshal(body, out)
}
