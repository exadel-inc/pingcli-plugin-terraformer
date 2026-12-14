package pingone

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/google/uuid"
)

// languageData mirrors the PingOne language resource. The pingone-go-client
// SDK has no Languages API, so responses are decoded straight into this type;
// its Go field names are what language.yaml source_path values reference.
type languageData struct {
	Id            string              `json:"id"`
	Locale        string              `json:"locale"`
	Name          string              `json:"name"`
	Enabled       bool                `json:"enabled"`
	Default       bool                `json:"default"`
	CustomerAdded bool                `json:"customerAdded"`
	Environment   languageEnvironment `json:"environment"`
}

type languageEnvironment struct {
	Id string `json:"id"`
}

type languageCollection struct {
	Embedded struct {
		Languages []languageData `json:"languages"`
	} `json:"_embedded"`
	Links struct {
		Next *struct {
			Href string `json:"href"`
		} `json:"next"`
	} `json:"_links"`
}

func init() {
	registerResource("pingone_language", resourceHandler{
		list: listLanguages,
		get:  getLanguage,
	})
}

// languagesURL builds the languages collection URL from the SDK's configured
// regional host, as fetchFlowVariableDeps does for its raw request.
func languagesURL(c *Client) string {
	cfg := c.apiClient.GetConfig()
	scheme := cfg.Scheme
	if scheme == "" {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/v1/environments/%s/languages", scheme, cfg.Host, c.environmentID)
}

func listLanguages(ctx context.Context, c *Client, _ string) ([]interface{}, error) {
	return fetchLanguages(ctx, c.apiClient.GetConfig().HTTPClient, languagesURL(c))
}

func getLanguage(ctx context.Context, c *Client, _ string, resourceID string) (interface{}, error) {
	languageID, err := uuid.Parse(resourceID)
	if err != nil {
		return nil, fmt.Errorf("invalid language ID: %w", err)
	}
	var language languageData
	if err := getLanguageJSON(ctx, c.apiClient.GetConfig().HTTPClient, languagesURL(c)+"/"+languageID.String(), &language); err != nil {
		return nil, fmt.Errorf("get language: %w", err)
	}
	return &language, nil
}

// fetchLanguages follows the collection's _links.next cursor and returns the
// customer-added languages. System-defined languages are present in every
// environment and are not managed by the pingone_language resource.
func fetchLanguages(ctx context.Context, httpClient *http.Client, pageURL string) ([]interface{}, error) {
	var result []interface{}
	for pageURL != "" {
		var page languageCollection
		if err := getLanguageJSON(ctx, httpClient, pageURL, &page); err != nil {
			return nil, fmt.Errorf("list languages: %w", err)
		}
		for i := range page.Embedded.Languages {
			if page.Embedded.Languages[i].CustomerAdded {
				result = append(result, &page.Embedded.Languages[i])
			}
		}
		pageURL = ""
		if page.Links.Next != nil {
			pageURL = page.Links.Next.Href
		}
	}
	return result, nil
}

func getLanguageJSON(ctx context.Context, httpClient *http.Client, reqURL string, out interface{}) error {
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
