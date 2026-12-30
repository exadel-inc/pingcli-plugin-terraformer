package pingone

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/google/uuid"
)

// agreementData mirrors the PingOne agreement JSON and the source_path values
// in agreement.yaml.
type agreementData struct {
	Id          string `json:"id"`
	Environment struct {
		Id string `json:"id"`
	} `json:"environment"`
	Name                string   `json:"name"`
	Description         *string  `json:"description"`
	ReconsentPeriodDays *float64 `json:"reconsentPeriodDays"`
}

type agreementsPage struct {
	Embedded struct {
		Agreements []agreementData `json:"agreements"`
	} `json:"_embedded"`
	Links struct {
		Next *struct {
			Href string `json:"href"`
		} `json:"next"`
	} `json:"_links"`
}

func init() {
	registerResource("pingone_agreement", resourceHandler{
		list: listAgreements,
		get:  getAgreement,
	})
}

// agreementsBaseURL returns the agreements collection URL for the export
// environment. The pingone-go-client SDK has no agreements API, so requests go
// through the SDK's configured HTTP client to keep the regional host and
// OAuth2 transport.
func agreementsBaseURL(c *Client) (string, *http.Client) {
	cfg := c.apiClient.GetConfig()
	scheme := cfg.Scheme
	if scheme == "" {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/v1/environments/%s/agreements", scheme, cfg.Host, c.environmentID), cfg.HTTPClient
}

func listAgreements(ctx context.Context, c *Client, _ string) ([]interface{}, error) {
	reqURL, httpClient := agreementsBaseURL(c)
	return fetchAgreements(ctx, httpClient, reqURL)
}

func getAgreement(ctx context.Context, c *Client, _ string, resourceID string) (interface{}, error) {
	if _, err := uuid.Parse(resourceID); err != nil {
		return nil, fmt.Errorf("invalid agreement ID: %w", err)
	}
	reqURL, httpClient := agreementsBaseURL(c)
	var agreement agreementData
	if err := getAgreementJSON(ctx, httpClient, reqURL+"/"+resourceID, &agreement); err != nil {
		return nil, fmt.Errorf("get agreement: %w", err)
	}
	return &agreement, nil
}

// fetchAgreements follows the _links.next cursor until all pages are read.
func fetchAgreements(ctx context.Context, httpClient *http.Client, reqURL string) ([]interface{}, error) {
	var result []interface{}
	for reqURL != "" {
		var page agreementsPage
		if err := getAgreementJSON(ctx, httpClient, reqURL, &page); err != nil {
			return nil, fmt.Errorf("list agreements: %w", err)
		}
		for i := range page.Embedded.Agreements {
			result = append(result, &page.Embedded.Agreements[i])
		}
		reqURL = ""
		if page.Links.Next != nil {
			reqURL = page.Links.Next.Href
		}
	}
	return result, nil
}

func getAgreementJSON(ctx context.Context, httpClient *http.Client, reqURL string, out interface{}) error {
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

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("%w: status %d: %s", errAccessDenied, resp.StatusCode, string(body))
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d: %s", resp.StatusCode, string(body))
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("parse response JSON: %w", err)
	}
	return nil
}
