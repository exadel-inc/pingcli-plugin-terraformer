package pingone

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// groupRoleAssignmentData is the projection consumed by group_role_assignment.yaml.
// Field names must match its source_paths. Exactly one Scope*Id field is set,
// selected by the assignment's scope type.
type groupRoleAssignmentData struct {
	Id                  string
	GroupId             string
	GroupName           string
	RoleId              string
	RoleName            string
	ScopeType           string
	ScopeApplicationId  *string
	ScopeEnvironmentId  *string
	ScopeOrganizationId *string
	ScopePopulationId   *string
}

func init() {
	registerResource("pingone_group_role_assignment", resourceHandler{
		list: listGroupRoleAssignments,
		get:  getGroupRoleAssignment,
	})
}

// listGroupRoleAssignments lists every group in the environment, then the role
// assignments of each group.
//
// pingone-go-client v0.13.x has no Groups, Roles or GroupRoleAssignments API, so
// these endpoints are called directly over the SDK's authenticated HTTP client.
// Revert to SDK calls once the client ships those APIs.
//
// The base URL is built from cfg.Scheme/cfg.Host (as listFlowIDs does) rather
// than ServerURLWithContext, because only Host carries the regional domain.
func listGroupRoleAssignments(ctx context.Context, c *Client, _ string) ([]interface{}, error) {
	cfg := c.apiClient.GetConfig()
	scheme := cfg.Scheme
	if scheme == "" {
		scheme = "https"
	}
	baseURL := fmt.Sprintf("%s://%s/v1", scheme, cfg.Host)
	result, skipped, err := fetchGroupRoleAssignments(ctx, baseURL, c.environmentID.String(), cfg.HTTPClient)
	for _, msg := range skipped {
		c.AddWarning(msg)
	}
	return result, err
}

// getGroupRoleAssignment has no direct endpoint to use: the assignment URL
// needs the owning group ID, which the import-style resourceID does not carry.
func getGroupRoleAssignment(ctx context.Context, c *Client, envID string, resourceID string) (interface{}, error) {
	all, err := listGroupRoleAssignments(ctx, c, envID)
	if err != nil {
		return nil, err
	}
	for _, item := range all {
		if a := item.(*groupRoleAssignmentData); a.Id == resourceID {
			return a, nil
		}
	}
	return nil, fmt.Errorf("get group role assignment: %s not found", resourceID)
}

type apiIDName struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type apiGroupRoleAssignment struct {
	ID   string `json:"id"`
	Role struct {
		ID string `json:"id"`
	} `json:"role"`
	Scope struct {
		ID   string `json:"id"`
		Type string `json:"type"`
	} `json:"scope"`
}

// fetchGroupRoleAssignments is the testable core of listGroupRoleAssignments.
// Assignments whose scope type has no Terraform scope_*_id attribute are
// skipped and described in the returned warnings.
func fetchGroupRoleAssignments(ctx context.Context, baseURL, environmentID string, httpClient *http.Client) ([]interface{}, []string, error) {
	var roles []apiIDName
	if err := listPingOneCollection(ctx, httpClient, baseURL+"/roles", "roles", &roles); err != nil {
		return nil, nil, fmt.Errorf("list roles: %w", err)
	}
	roleNames := make(map[string]string, len(roles))
	for _, r := range roles {
		roleNames[r.ID] = r.Name
	}

	envURL := fmt.Sprintf("%s/environments/%s", baseURL, environmentID)
	var groups []apiIDName
	if err := listPingOneCollection(ctx, httpClient, envURL+"/groups", "groups", &groups); err != nil {
		return nil, nil, fmt.Errorf("list groups: %w", err)
	}

	var result []interface{}
	var warnings []string
	for _, g := range groups {
		var assignments []apiGroupRoleAssignment
		url := fmt.Sprintf("%s/groups/%s/roleAssignments", envURL, g.ID)
		if err := listPingOneCollection(ctx, httpClient, url, "roleAssignments", &assignments); err != nil {
			return nil, nil, fmt.Errorf("list role assignments for group id=%s name=%q: %w", g.ID, g.Name, err)
		}
		for _, a := range assignments {
			d := &groupRoleAssignmentData{
				Id:        a.ID,
				GroupId:   g.ID,
				GroupName: g.Name,
				RoleId:    a.Role.ID,
				RoleName:  roleNames[a.Role.ID],
				ScopeType: a.Scope.Type,
			}
			scopeID := a.Scope.ID
			switch a.Scope.Type {
			case "APPLICATION":
				d.ScopeApplicationId = &scopeID
			case "ENVIRONMENT":
				d.ScopeEnvironmentId = &scopeID
			case "ORGANIZATION":
				d.ScopeOrganizationId = &scopeID
			case "POPULATION":
				d.ScopePopulationId = &scopeID
			default:
				warnings = append(warnings, fmt.Sprintf("Skipping role assignment %s on group %q: unsupported scope type %q.", a.ID, g.Name, a.Scope.Type))
				continue
			}
			result = append(result, d)
		}
	}
	return result, warnings, nil
}

// listPingOneCollection GETs a PingOne HAL collection, following _links.next
// across pages, and decodes every _embedded[key] item into out.
func listPingOneCollection[T any](ctx context.Context, httpClient *http.Client, url, key string, out *[]T) error {
	for url != "" {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return fmt.Errorf("create request: %w", err)
		}
		req.Header.Set("Accept", "application/json")

		resp, err := httpClient.Do(req)
		if err != nil {
			return fmt.Errorf("execute request: %w", err)
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			return fmt.Errorf("read response: %w", err)
		}
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("unexpected status %d: %s", resp.StatusCode, string(body))
		}

		var page struct {
			Embedded map[string][]T `json:"_embedded"`
			Links    struct {
				Next struct {
					Href string `json:"href"`
				} `json:"next"`
			} `json:"_links"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return fmt.Errorf("parse response: %w", err)
		}
		*out = append(*out, page.Embedded[key]...)
		url = page.Links.Next.Href
	}
	return nil
}
