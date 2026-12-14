package pingone

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// The identity-provider APIs are called over raw HTTP because pingone-go-client
// v0.13.x exposes neither IdentityProvidersApi nor IdentityProviderAttributesApi
// (nor any identity-provider model). Revert to the SDK once it ships them.
//
// The parent identity-provider IDs are listed inline here because
// pingone_identity_provider is not yet exported; when it is, this handler can
// list its parents through that resource's lister instead.

// identityProviderAttributeData mirrors one item of
// GET /environments/{envID}/identityProviders/{idpID}/attributes, which
// returns complete attribute objects (no per-item GET needed).
// IdentityProvider.Name is not in the API response; the lister fills it from
// the parent identity provider for the resource label.
type identityProviderAttributeData struct {
	Id               string              `json:"id"`
	Name             string              `json:"name"`
	Value            string              `json:"value"`
	Update           string              `json:"update"`
	MappingType      string              `json:"mappingType"`
	Environment      idpAttributeRef     `json:"environment"`
	IdentityProvider identityProviderRef `json:"identityProvider"`
}

type idpAttributeRef struct {
	Id string `json:"id"`
}

type identityProviderRef struct {
	Id   string `json:"id"`
	Name string `json:"name"`
}

func init() {
	registerResource("pingone_identity_provider_attribute", resourceHandler{
		list: listIdentityProviderAttributes,
		get:  getIdentityProviderAttribute,
	})
}

// pingOneBaseURL returns the API base URL (".../v1"). The SDK resolves the
// regional host into cfg.Host rather than its server template, so
// cfg.ServerURLWithContext would always yield the ".com" host.
func pingOneBaseURL(c *Client) (string, *http.Client) {
	cfg := c.apiClient.GetConfig()
	scheme := cfg.Scheme
	if scheme == "" {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/v1", scheme, cfg.Host), cfg.HTTPClient
}

func listIdentityProviderAttributes(ctx context.Context, c *Client, _ string) ([]interface{}, error) {
	base, httpClient := pingOneBaseURL(c)
	return fetchIdentityProviderAttributes(ctx, httpClient, base, c.environmentID.String())
}

func getIdentityProviderAttribute(ctx context.Context, c *Client, _ string, compositeID string) (interface{}, error) {
	base, httpClient := pingOneBaseURL(c)
	return fetchIdentityProviderAttribute(ctx, httpClient, base, c.environmentID.String(), compositeID)
}

// fetchIdentityProviderAttributes is the testable core of
// listIdentityProviderAttributes: it lists every identity provider in the
// environment, then every attribute mapping of each.
func fetchIdentityProviderAttributes(ctx context.Context, httpClient *http.Client, base, envID string) ([]interface{}, error) {
	idps, err := fetchPingOneCollection[identityProviderRef](ctx, httpClient,
		fmt.Sprintf("%s/environments/%s/identityProviders", base, envID), "identityProviders")
	if err != nil {
		return nil, fmt.Errorf("list identity providers: %w", err)
	}

	var result []interface{}
	for _, idp := range idps {
		attrs, err := fetchPingOneCollection[identityProviderAttributeData](ctx, httpClient,
			fmt.Sprintf("%s/environments/%s/identityProviders/%s/attributes", base, envID, idp.Id), "attributes")
		if err != nil {
			return nil, fmt.Errorf("list identity provider attributes for %s: %w", idp.Id, err)
		}
		for i := range attrs {
			attrs[i].IdentityProvider = idp
			result = append(result, &attrs[i])
		}
	}
	return result, nil
}

// fetchIdentityProviderAttribute fetches one attribute by its composite
// "identityProviderID/attributeID" resource ID, plus its parent provider's
// name for the label.
func fetchIdentityProviderAttribute(ctx context.Context, httpClient *http.Client, base, envID, compositeID string) (*identityProviderAttributeData, error) {
	idpID, attrID, ok := strings.Cut(compositeID, "/")
	if !ok || idpID == "" || attrID == "" {
		return nil, fmt.Errorf("identity provider attribute resourceID must be identityProviderID/attributeID, got: %s", compositeID)
	}
	idpURL := fmt.Sprintf("%s/environments/%s/identityProviders/%s", base, envID, idpID)

	var idp identityProviderRef
	if err := getPingOneJSON(ctx, httpClient, idpURL, &idp); err != nil {
		return nil, fmt.Errorf("get identity provider: %w", err)
	}
	var attr identityProviderAttributeData
	if err := getPingOneJSON(ctx, httpClient, idpURL+"/attributes/"+attrID, &attr); err != nil {
		return nil, fmt.Errorf("get identity provider attribute: %w", err)
	}
	attr.IdentityProvider = idp
	return &attr, nil
}

// fetchPingOneCollection reads every page of a PingOne list endpoint,
// decoding _embedded[key] items and following _links.next.href.
func fetchPingOneCollection[T any](ctx context.Context, httpClient *http.Client, url, key string) ([]T, error) {
	var out []T
	for url != "" {
		var page struct {
			Embedded map[string][]T `json:"_embedded"`
			Links    struct {
				Next struct {
					Href string `json:"href"`
				} `json:"next"`
			} `json:"_links"`
		}
		if err := getPingOneJSON(ctx, httpClient, url, &page); err != nil {
			return nil, err
		}
		out = append(out, page.Embedded[key]...)
		url = page.Links.Next.Href
	}
	return out, nil
}

func getPingOneJSON(ctx context.Context, httpClient *http.Client, url string, v interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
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
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("parse response: %w", err)
	}
	return nil
}
