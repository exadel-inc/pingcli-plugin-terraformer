package pingone

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

// keyRotationPolicy is the projection of the PingOne key rotation policy
// response, matching the source_path values in key_rotation_policy.yaml.
//
// pingone-go-client v0.13.x does not ship a KeyRotationPoliciesApi, so the
// handlers below call the REST endpoints directly with the SDK's authenticated
// HTTP client. Revert to the SDK once it exposes
// KeyRotationPoliciesApi.GetKeyRotationPolicies / GetKeyRotationPolicy.
type keyRotationPolicy struct {
	Id                 string  `json:"id"`
	Name               string  `json:"name"`
	Algorithm          string  `json:"algorithm"`
	KeyLength          int32   `json:"keyLength"`
	SignatureAlgorithm string  `json:"signatureAlgorithm"`
	SubjectDN          string  `json:"subjectDN"`
	UsageType          string  `json:"usageType"`
	RotationPeriod     *int32  `json:"rotationPeriod,omitempty"`
	ValidityPeriod     *int32  `json:"validityPeriod,omitempty"`
	CurrentKeyId       *string `json:"currentKeyId,omitempty"`
	NextKeyId          *string `json:"nextKeyId,omitempty"`
	RotatedAt          *string `json:"rotatedAt,omitempty"`
}

type keyRotationPolicyPage struct {
	Embedded struct {
		KeyRotationPolicies []keyRotationPolicy `json:"keyRotationPolicies"`
	} `json:"_embedded"`
	Links struct {
		Next *struct {
			Href string `json:"href"`
		} `json:"next"`
	} `json:"_links"`
}

func init() {
	registerResource("pingone_key_rotation_policy", resourceHandler{
		list: listKeyRotationPolicies,
		get:  getKeyRotationPolicy,
	})
}

// keyRotationPoliciesURL returns the collection URL for the client's environment.
// Scheme and Host are used (as in listFlowIDs) because the SDK resolves the
// regional API domain into cfg.Host, not into its server URL template.
func (c *Client) keyRotationPoliciesURL() (string, *http.Client) {
	cfg := c.apiClient.GetConfig()
	scheme := cfg.Scheme
	if scheme == "" {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/v1/environments/%s/keyRotationPolicies", scheme, cfg.Host, c.environmentID), cfg.HTTPClient
}

func listKeyRotationPolicies(ctx context.Context, c *Client, _ string) ([]interface{}, error) {
	collectionURL, httpClient := c.keyRotationPoliciesURL()
	policies, err := fetchKeyRotationPolicies(ctx, collectionURL, httpClient)
	if err != nil {
		return nil, fmt.Errorf("list key rotation policies: %w", err)
	}
	return policies, nil
}

func getKeyRotationPolicy(ctx context.Context, c *Client, _ string, resourceID string) (interface{}, error) {
	collectionURL, httpClient := c.keyRotationPoliciesURL()
	var policy keyRotationPolicy
	if err := getKeyRotationPolicyJSON(ctx, collectionURL+"/"+url.PathEscape(resourceID), httpClient, &policy); err != nil {
		return nil, fmt.Errorf("get key rotation policy %s: %w", resourceID, err)
	}
	return &policy, nil
}

// fetchKeyRotationPolicies follows the collection's _links.next cursor until
// exhausted. Next links on another host are rejected so the bearer token is
// never sent off the PingOne API domain.
func fetchKeyRotationPolicies(ctx context.Context, collectionURL string, httpClient *http.Client) ([]interface{}, error) {
	base, err := url.Parse(collectionURL)
	if err != nil {
		return nil, fmt.Errorf("parse collection URL: %w", err)
	}
	result := []interface{}{}
	for next := collectionURL; next != ""; {
		var page keyRotationPolicyPage
		if err := getKeyRotationPolicyJSON(ctx, next, httpClient, &page); err != nil {
			return nil, err
		}
		for i := range page.Embedded.KeyRotationPolicies {
			result = append(result, &page.Embedded.KeyRotationPolicies[i])
		}
		next = ""
		if page.Links.Next != nil && page.Links.Next.Href != "" {
			nextURL, err := url.Parse(page.Links.Next.Href)
			if err != nil {
				return nil, fmt.Errorf("parse next link: %w", err)
			}
			nextURL = base.ResolveReference(nextURL)
			if nextURL.Host != base.Host {
				return nil, fmt.Errorf("next link host %q does not match API host %q", nextURL.Host, base.Host)
			}
			next = nextURL.String()
		}
	}
	return result, nil
}

func getKeyRotationPolicyJSON(ctx context.Context, rawURL string, httpClient *http.Client, out interface{}) error {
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
