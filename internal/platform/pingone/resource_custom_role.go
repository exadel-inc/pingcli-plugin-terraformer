package pingone

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

func init() {
	registerResource("pingone_custom_role", resourceHandler{
		list: listCustomRoles,
		get:  getCustomRole,
	})
}

// customRole is a local response struct for the PingOne roles endpoint.
//
// The SDK is not used because pingone-go-client (v0.13.x) has no
// CustomAdminRolesApi. Replace these direct HTTP calls with
// CustomAdminRolesApi.ReadAllCustomAdminRoles / ReadOneCustomAdminRole once the
// SDK ships them.
type customRole struct {
	Id              string          `json:"id"`
	Name            string          `json:"name"`
	Description     *string         `json:"description,omitempty"`
	Type            string          `json:"type"`
	ApplicableTo    []string        `json:"applicableTo"`
	CanBeAssignedBy []customRoleRef `json:"canBeAssignedBy"`
	Permissions     []customRoleRef `json:"permissions"`
	Environment     customRoleRef   `json:"environment"`
}

type customRoleRef struct {
	Id string `json:"id"`
}

type customRolePage struct {
	Embedded struct {
		Roles []customRole `json:"roles"`
	} `json:"_embedded"`
	Links struct {
		Next *struct {
			Href string `json:"href"`
		} `json:"next"`
	} `json:"_links"`
}

func customRolesURL(c *Client) string {
	cfg := c.apiClient.GetConfig()
	scheme := cfg.Scheme
	if scheme == "" {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/v1/environments/%s/roles", scheme, cfg.Host, c.environmentID)
}

func listCustomRoles(ctx context.Context, c *Client, _ string) ([]interface{}, error) {
	roles, err := fetchCustomRoles(ctx, c.apiClient.GetConfig().HTTPClient, customRolesURL(c), c.environmentID.String())
	if err != nil {
		return nil, fmt.Errorf("list custom roles: %w", err)
	}
	return roles, nil
}

func getCustomRole(ctx context.Context, c *Client, _ string, resourceID string) (interface{}, error) {
	var role customRole
	reqURL := customRolesURL(c) + "/" + url.PathEscape(resourceID)
	if err := getJSON(ctx, c.apiClient.GetConfig().HTTPClient, reqURL, &role); err != nil {
		return nil, fmt.Errorf("get custom role: %w", err)
	}
	role.Environment.Id = c.environmentID.String()
	return &role, nil
}

// fetchCustomRoles follows the cursor (_links.next) through every page of the
// roles endpoint. The endpoint also returns built-in platform roles, which are
// not managed by pingone_custom_role, so only type CUSTOM is kept.
func fetchCustomRoles(ctx context.Context, httpClient *http.Client, reqURL, environmentID string) ([]interface{}, error) {
	var result []interface{}
	for reqURL != "" {
		var page customRolePage
		if err := getJSON(ctx, httpClient, reqURL, &page); err != nil {
			return nil, err
		}
		for i := range page.Embedded.Roles {
			role := &page.Embedded.Roles[i]
			if role.Type != "CUSTOM" {
				continue
			}
			role.Environment.Id = environmentID
			result = append(result, role)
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
