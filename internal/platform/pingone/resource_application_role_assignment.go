package pingone

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

func init() {
	registerResource("pingone_application_role_assignment", resourceHandler{
		list: listApplicationRoleAssignments,
		get:  getApplicationRoleAssignment,
	})
}

// The handlers in this file call the PingOne Platform REST API directly
// because pingone-go-client v0.13.x has no Applications, ApplicationRoleAssignments
// or Roles API. Revert to the SDK once it ships those services.

type idRef struct {
	ID string `json:"id"`
}

type halPage struct {
	Embedded json.RawMessage `json:"_embedded"`
	Links    struct {
		Next *struct {
			Href string `json:"href"`
		} `json:"next"`
	} `json:"_links"`
}

type restApplication struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

type restRole struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// applicationRoleAssignment is the API shape of a role assignment, plus the
// fields the Terraform schema needs that the API does not return directly:
// the parent application ID, a label name, and the scope split per type.
type applicationRoleAssignment struct {
	Id    string `json:"id"`
	Role  idRef  `json:"role"`
	Scope struct {
		ID   string `json:"id"`
		Type string `json:"type"`
	} `json:"scope"`
	ReadOnly bool `json:"readOnly"`

	ApplicationId       string `json:"-"`
	Name                string `json:"-"`
	ScopeEnvironmentId  string `json:"-"`
	ScopeOrganizationId string `json:"-"`
	ScopePopulationId   string `json:"-"`
	ScopeApplicationId  string `json:"-"`
}

// restBaseURL returns the API base URL (scheme://host) from the SDK config.
func (c *Client) restBaseURL() (string, *http.Client) {
	cfg := c.apiClient.GetConfig()
	scheme := cfg.Scheme
	if scheme == "" {
		scheme = "https"
	}
	return scheme + "://" + cfg.Host, cfg.HTTPClient
}

func listApplicationRoleAssignments(ctx context.Context, c *Client, _ string) ([]interface{}, error) {
	base, httpClient := c.restBaseURL()
	assignments, err := fetchApplicationRoleAssignments(ctx, httpClient, base, c.environmentID.String())
	if err != nil {
		return nil, err
	}
	result := make([]interface{}, 0, len(assignments))
	for _, a := range assignments {
		result = append(result, a)
	}
	return result, nil
}

// getApplicationRoleAssignment parses a composite "applicationID/assignmentID" resource ID.
func getApplicationRoleAssignment(ctx context.Context, c *Client, _ string, compositeID string) (interface{}, error) {
	parts := strings.SplitN(compositeID, "/", 2)
	if len(parts) != 2 {
		return nil, fmt.Errorf("application role assignment resourceID must be applicationID/assignmentID, got: %s", compositeID)
	}
	base, httpClient := c.restBaseURL()
	return fetchApplicationRoleAssignment(ctx, httpClient, base, c.environmentID.String(), parts[0], parts[1])
}

// fetchApplicationRoleAssignments is the testable core of listApplicationRoleAssignments.
func fetchApplicationRoleAssignments(ctx context.Context, httpClient *http.Client, base, envID string) ([]*applicationRoleAssignment, error) {
	var apps []restApplication
	if err := restList(ctx, httpClient, fmt.Sprintf("%s/v1/environments/%s/applications", base, envID), "applications", &apps); err != nil {
		return nil, fmt.Errorf("list applications: %w", err)
	}
	roleNames, err := fetchRoleNames(ctx, httpClient, base)
	if err != nil {
		return nil, err
	}

	var out []*applicationRoleAssignment
	for _, app := range apps {
		// Only worker applications can hold role assignments.
		if app.Type != "WORKER" {
			continue
		}
		var assignments []*applicationRoleAssignment
		url := fmt.Sprintf("%s/v1/environments/%s/applications/%s/roleAssignments", base, envID, app.ID)
		if err := restList(ctx, httpClient, url, "roleAssignments", &assignments); err != nil {
			return nil, fmt.Errorf("list role assignments for application id=%s name=%q: %w", app.ID, app.Name, err)
		}
		for _, a := range assignments {
			completeApplicationRoleAssignment(a, app, roleNames)
		}
		out = append(out, assignments...)
	}
	return out, nil
}

// fetchApplicationRoleAssignment is the testable core of getApplicationRoleAssignment.
func fetchApplicationRoleAssignment(ctx context.Context, httpClient *http.Client, base, envID, appID, assignmentID string) (*applicationRoleAssignment, error) {
	var app restApplication
	if err := restGet(ctx, httpClient, fmt.Sprintf("%s/v1/environments/%s/applications/%s", base, envID, appID), &app); err != nil {
		return nil, fmt.Errorf("get application: %w", err)
	}
	var a applicationRoleAssignment
	url := fmt.Sprintf("%s/v1/environments/%s/applications/%s/roleAssignments/%s", base, envID, appID, assignmentID)
	if err := restGet(ctx, httpClient, url, &a); err != nil {
		return nil, fmt.Errorf("get application role assignment: %w", err)
	}
	roleNames, err := fetchRoleNames(ctx, httpClient, base)
	if err != nil {
		return nil, err
	}
	completeApplicationRoleAssignment(&a, app, roleNames)
	return &a, nil
}

func fetchRoleNames(ctx context.Context, httpClient *http.Client, base string) (map[string]string, error) {
	var roles []restRole
	if err := restList(ctx, httpClient, base+"/v1/roles", "roles", &roles); err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	names := make(map[string]string, len(roles))
	for _, r := range roles {
		names[r.ID] = r.Name
	}
	return names, nil
}

// completeApplicationRoleAssignment fills the derived fields: the parent
// application, a label name ("<app> <role> <scope type>"), and the scope ID
// placed in the scope_*_id attribute matching the scope type.
func completeApplicationRoleAssignment(a *applicationRoleAssignment, app restApplication, roleNames map[string]string) {
	a.ApplicationId = app.ID
	roleName := roleNames[a.Role.ID]
	if roleName == "" {
		roleName = a.Role.ID
	}
	a.Name = strings.Join([]string{app.Name, roleName, strings.ToLower(a.Scope.Type)}, " ")
	switch a.Scope.Type {
	case "ENVIRONMENT":
		a.ScopeEnvironmentId = a.Scope.ID
	case "ORGANIZATION":
		a.ScopeOrganizationId = a.Scope.ID
	case "POPULATION":
		a.ScopePopulationId = a.Scope.ID
	case "APPLICATION":
		a.ScopeApplicationId = a.Scope.ID
	}
}

// restList GETs a HAL collection, following _links.next across pages, and
// appends the items under _embedded.<key> to out (a pointer to a slice).
func restList[T any](ctx context.Context, httpClient *http.Client, url, key string, out *[]T) error {
	for url != "" {
		var page halPage
		if err := restGet(ctx, httpClient, url, &page); err != nil {
			return err
		}
		if len(page.Embedded) > 0 {
			var embedded map[string]json.RawMessage
			if err := json.Unmarshal(page.Embedded, &embedded); err != nil {
				return fmt.Errorf("parse _embedded: %w", err)
			}
			if raw, ok := embedded[key]; ok {
				var items []T
				if err := json.Unmarshal(raw, &items); err != nil {
					return fmt.Errorf("parse _embedded.%s: %w", key, err)
				}
				*out = append(*out, items...)
			}
		}
		url = ""
		if page.Links.Next != nil {
			url = page.Links.Next.Href
		}
	}
	return nil
}

func restGet(ctx context.Context, httpClient *http.Client, url string, out interface{}) error {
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
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("parse response: %w", err)
	}
	return nil
}
