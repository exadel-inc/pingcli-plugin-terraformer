package pingone

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// The pingone-go-client SDK (v0.13.x) has no Applications API, so system
// applications are read through the client's authenticated HTTP client with
// locally defined response structs. Switch to ApplicationsApi.ReadAllApplications
// / ReadOneApplication once the SDK ships them.

// systemApplicationTypes are the application types managed by
// pingone_system_application; all other applications are skipped.
var systemApplicationTypes = map[string]bool{
	"PING_ONE_PORTAL":       true,
	"PING_ONE_SELF_SERVICE": true,
}

// systemApplicationResponse mirrors the fields of the PingOne application
// JSON that pingone_system_application needs.
type systemApplicationResponse struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	Enabled     bool   `json:"enabled"`
	Environment struct {
		ID string `json:"id"`
	} `json:"environment"`
	ApplyDefaultTheme        *bool `json:"applyDefaultTheme"`
	EnableDefaultThemeFooter *bool `json:"enableDefaultThemeFooter"`
	AccessControl            *struct {
		Role *struct {
			Type string `json:"type"`
		} `json:"role"`
		Group *struct {
			Type   string `json:"type"`
			Groups []struct {
				ID string `json:"id"`
			} `json:"groups"`
		} `json:"group"`
	} `json:"accessControl"`
}

type systemApplicationCollection struct {
	Embedded struct {
		Applications []systemApplicationResponse `json:"applications"`
	} `json:"_embedded"`
	Links struct {
		Next *struct {
			Href string `json:"href"`
		} `json:"next"`
	} `json:"_links"`
}

// systemApplicationData projects a system application into the shape expected
// by the system_application.yaml source_path values.
type systemApplicationData struct {
	Id                        string
	Name                      string
	Type                      string
	Enabled                   bool
	Environment               systemApplicationEnvironmentData
	ApplyDefaultTheme         *bool
	EnableDefaultThemeFooter  *bool
	AccessControlRoleType     *string
	AccessControlGroupOptions *systemApplicationGroupOptionsData
}

type systemApplicationEnvironmentData struct {
	Id string
}

type systemApplicationGroupOptionsData struct {
	Type   string
	Groups []string
}

func init() {
	registerResource("pingone_system_application", resourceHandler{
		list: listSystemApplications,
		get:  getSystemApplication,
	})
}

func toSystemApplicationData(app *systemApplicationResponse) *systemApplicationData {
	data := &systemApplicationData{
		Id:                       app.ID,
		Name:                     app.Name,
		Type:                     app.Type,
		Enabled:                  app.Enabled,
		Environment:              systemApplicationEnvironmentData{Id: app.Environment.ID},
		ApplyDefaultTheme:        app.ApplyDefaultTheme,
		EnableDefaultThemeFooter: app.EnableDefaultThemeFooter,
	}
	if ac := app.AccessControl; ac != nil {
		if ac.Role != nil && ac.Role.Type != "" {
			roleType := ac.Role.Type
			data.AccessControlRoleType = &roleType
		}
		if ac.Group != nil {
			groups := make([]string, len(ac.Group.Groups))
			for i, g := range ac.Group.Groups {
				groups[i] = g.ID
			}
			data.AccessControlGroupOptions = &systemApplicationGroupOptionsData{Type: ac.Group.Type, Groups: groups}
		}
	}
	return data
}

func applicationsURL(c *Client) string {
	cfg := c.apiClient.GetConfig()
	scheme := cfg.Scheme
	if scheme == "" {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/v1/environments/%s/applications", scheme, cfg.Host, c.environmentID.String())
}

func listSystemApplications(ctx context.Context, c *Client, _ string) ([]interface{}, error) {
	result, err := fetchSystemApplications(ctx, c.apiClient.GetConfig().HTTPClient, applicationsURL(c))
	if err != nil {
		return nil, fmt.Errorf("list system applications: %w", err)
	}
	return result, nil
}

func getSystemApplication(ctx context.Context, c *Client, _ string, resourceID string) (interface{}, error) {
	var app systemApplicationResponse
	if err := getJSON(ctx, c.apiClient.GetConfig().HTTPClient, applicationsURL(c)+"/"+resourceID, &app); err != nil {
		return nil, fmt.Errorf("get system application: %w", err)
	}
	if !systemApplicationTypes[app.Type] {
		return nil, fmt.Errorf("get system application: application %s has type %q, not a system application", resourceID, app.Type)
	}
	return toSystemApplicationData(&app), nil
}

// fetchSystemApplications follows the cursor pagination (_links.next) of the
// applications list and keeps only system applications. The list returns full
// application objects, so no per-item GET is needed.
func fetchSystemApplications(ctx context.Context, httpClient *http.Client, reqURL string) ([]interface{}, error) {
	result := []interface{}{}
	for reqURL != "" {
		var page systemApplicationCollection
		if err := getJSON(ctx, httpClient, reqURL, &page); err != nil {
			return nil, err
		}
		for i := range page.Embedded.Applications {
			app := &page.Embedded.Applications[i]
			if systemApplicationTypes[app.Type] {
				result = append(result, toSystemApplicationData(app))
			}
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
