package pingone

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// identityPropagationPlan mirrors the Identity Propagation Plan API resource.
// Field names match the source_path values in identity_propagation_plan.yaml.
type identityPropagationPlan struct {
	Id          string `json:"id"`
	Name        string `json:"name"`
	Environment struct {
		Id string `json:"id"`
	} `json:"environment"`
}

type identityPropagationPlanPage struct {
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

// The handlers below call the REST API directly because pingone-go-client
// (v0.13.x) has no IdentityPropagationPlansApi. Switch to the SDK's
// ReadAllPlans / ReadOnePlan once it ships them.

func identityPropagationPlansURL(c *Client) string {
	cfg := c.apiClient.GetConfig()
	scheme := cfg.Scheme
	if scheme == "" {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/v1/environments/%s/propagation/plans", scheme, cfg.Host, c.environmentID)
}

func listIdentityPropagationPlans(ctx context.Context, c *Client, _ string) ([]interface{}, error) {
	return fetchIdentityPropagationPlans(ctx, c.apiClient.GetConfig().HTTPClient, identityPropagationPlansURL(c))
}

func getIdentityPropagationPlan(ctx context.Context, c *Client, _ string, resourceID string) (interface{}, error) {
	var plan identityPropagationPlan
	if err := getPingOneJSON(ctx, c.apiClient.GetConfig().HTTPClient, identityPropagationPlansURL(c)+"/"+resourceID, &plan); err != nil {
		return nil, fmt.Errorf("get identity propagation plan %s: %w", resourceID, err)
	}
	return &plan, nil
}

// fetchIdentityPropagationPlans follows the cursor-based _links.next chain
// starting at listURL and returns every plan.
func fetchIdentityPropagationPlans(ctx context.Context, httpClient *http.Client, listURL string) ([]interface{}, error) {
	result := []interface{}{}
	for next := listURL; next != ""; {
		var page identityPropagationPlanPage
		if err := getPingOneJSON(ctx, httpClient, next, &page); err != nil {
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

func getPingOneJSON(ctx context.Context, httpClient *http.Client, rawURL string, out interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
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
