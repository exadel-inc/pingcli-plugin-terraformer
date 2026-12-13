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

// identityPropagationPlan mirrors the identity propagation plan API payload in
// the shape expected by identity_propagation_plan.yaml source_path values.
// pingone-go-client (through v0.13.1) has no IdentityPropagationPlansApi, so
// the endpoint is called directly through the SDK's authenticated HTTP client.
type identityPropagationPlan struct {
	Id          string
	Name        string
	Environment struct {
		Id string
	}
}

type identityPropagationPlanCollection struct {
	Embedded struct {
		Plans []identityPropagationPlan `json:"plans"`
	} `json:"_embedded"`
	Links struct {
		Next *struct {
			Href string `json:"href"`
		} `json:"next"`
	} `json:"_links"`
}

func init() {
	registerResource("pingone_identity_propagation_plan", resourceHandler{
		list: listIdentityPropagationPlans,
		get:  getIdentityPropagationPlan,
	})
}

func listIdentityPropagationPlans(ctx context.Context, c *Client, _ string) ([]interface{}, error) {
	next, err := c.identityPropagationPlansURL(ctx, "")
	if err != nil {
		return nil, fmt.Errorf("list identity propagation plans: %w", err)
	}

	var result []interface{}
	for next != "" {
		var page identityPropagationPlanCollection
		if err := c.getJSON(ctx, next, &page); err != nil {
			return nil, fmt.Errorf("list identity propagation plans: %w", err)
		}
		for i := range page.Embedded.Plans {
			result = append(result, &page.Embedded.Plans[i])
		}
		next = ""
		if page.Links.Next != nil {
			next = page.Links.Next.Href
		}
	}
	return result, nil
}

func getIdentityPropagationPlan(ctx context.Context, c *Client, _ string, resourceID string) (interface{}, error) {
	planUUID, err := uuid.Parse(resourceID)
	if err != nil {
		return nil, fmt.Errorf("invalid identity propagation plan ID: %w", err)
	}
	planURL, err := c.identityPropagationPlansURL(ctx, "/"+planUUID.String())
	if err != nil {
		return nil, fmt.Errorf("get identity propagation plan: %w", err)
	}
	var plan identityPropagationPlan
	if err := c.getJSON(ctx, planURL, &plan); err != nil {
		return nil, fmt.Errorf("get identity propagation plan: %w", err)
	}
	return &plan, nil
}

// identityPropagationPlansURL resolves the plans endpoint the same way the SDK
// does: server URL from the configuration, host overridden by the region domain.
func (c *Client) identityPropagationPlansURL(ctx context.Context, suffix string) (string, error) {
	cfg := c.apiClient.GetConfig()
	base, err := cfg.ServerURLWithContext(ctx, "")
	if err != nil {
		return "", err
	}
	u, err := url.Parse(base + "/environments/" + c.environmentID.String() + "/propagation/plans" + suffix)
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
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("GET %s: %s: %s", req.URL.Path, resp.Status, body)
	}
	return json.Unmarshal(body, out)
}
