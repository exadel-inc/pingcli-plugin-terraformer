package pingone

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pingidentity/pingcli-plugin-terraformer/definitions"
	"github.com/pingidentity/pingcli-plugin-terraformer/internal/core"
	"github.com/pingidentity/pingcli-plugin-terraformer/internal/schema"
)

// newRoleAssignmentServer serves a two-page application list (one worker,
// one non-worker app), the role list, and role assignments for the worker app.
func newRoleAssignmentServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/v1/environments/env-1/applications", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("cursor") == "" {
			_, _ = fmt.Fprintf(w, `{"_embedded":{"applications":[{"id":"app-oidc","name":"Web","type":"WEB_APP"}]},"_links":{"next":{"href":"%s/v1/environments/env-1/applications?cursor=2"}}}`, srv.URL)
			return
		}
		_, _ = fmt.Fprint(w, `{"_embedded":{"applications":[{"id":"app-w","name":"Worker","type":"WORKER"}]},"_links":{}}`)
	})
	mux.HandleFunc("/v1/environments/env-1/applications/app-oidc/roleAssignments", func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("role assignments requested for non-worker application")
	})
	mux.HandleFunc("/v1/environments/env-1/applications/app-w", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `{"id":"app-w","name":"Worker","type":"WORKER"}`)
	})
	mux.HandleFunc("/v1/roles", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `{"_embedded":{"roles":[{"id":"role-1","name":"Environment Admin"},{"id":"role-2","name":"Identity Data Admin"}]}}`)
	})
	mux.HandleFunc("/v1/environments/env-1/applications/app-w/roleAssignments", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `{"_embedded":{"roleAssignments":[
			{"id":"ra-1","role":{"id":"role-1"},"scope":{"id":"env-1","type":"ENVIRONMENT"},"environment":{"id":"env-1"},"readOnly":false},
			{"id":"ra-2","role":{"id":"role-2"},"scope":{"id":"pop-1","type":"POPULATION"},"environment":{"id":"env-1"},"readOnly":false}
		]}}`)
	})
	mux.HandleFunc("/v1/environments/env-1/applications/app-w/roleAssignments/ra-2", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `{"id":"ra-2","role":{"id":"role-2"},"scope":{"id":"pop-1","type":"POPULATION"}}`)
	})
	mux.HandleFunc("/v1/environments/env-1/applications/app-w/roleAssignments/missing", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = fmt.Fprint(w, `{"code":"NOT_FOUND"}`)
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchApplicationRoleAssignments(t *testing.T) {
	srv := newRoleAssignmentServer(t)

	got, err := fetchApplicationRoleAssignments(context.Background(), srv.Client(), srv.URL, "env-1")
	require.NoError(t, err)
	require.Len(t, got, 2)

	assert.Equal(t, "ra-1", got[0].Id)
	assert.Equal(t, "app-w", got[0].ApplicationId)
	assert.Equal(t, "role-1", got[0].Role.ID)
	assert.Equal(t, "Worker Environment Admin environment", got[0].Name)
	assert.Equal(t, "env-1", got[0].ScopeEnvironmentId)
	assert.Empty(t, got[0].ScopePopulationId)

	assert.Equal(t, "pop-1", got[1].ScopePopulationId)
	assert.Empty(t, got[1].ScopeEnvironmentId)
}

func TestFetchApplicationRoleAssignment(t *testing.T) {
	srv := newRoleAssignmentServer(t)

	got, err := fetchApplicationRoleAssignment(context.Background(), srv.Client(), srv.URL, "env-1", "app-w", "ra-2")
	require.NoError(t, err)
	assert.Equal(t, "app-w", got.ApplicationId)
	assert.Equal(t, "Worker Identity Data Admin population", got.Name)
	assert.Equal(t, "pop-1", got.ScopePopulationId)

	_, err = fetchApplicationRoleAssignment(context.Background(), srv.Client(), srv.URL, "env-1", "app-w", "missing")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unexpected status 404")
}

func TestGetApplicationRoleAssignment_InvalidID(t *testing.T) {
	_, err := getApplicationRoleAssignment(context.Background(), nil, "", "no-slash")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "applicationID/assignmentID")
}

func TestApplicationRoleAssignment_ProcessedByDefinition(t *testing.T) {
	registry := schema.NewRegistry()
	require.NoError(t, registry.LoadFromFS(definitions.FS, "pingone"))

	a := &applicationRoleAssignment{Id: "ra-1", Role: idRef{ID: "role-1"}}
	a.Scope.ID, a.Scope.Type = "org-1", "ORGANIZATION"
	completeApplicationRoleAssignment(a, restApplication{ID: "app-w", Name: "Worker"}, map[string]string{"role-1": "Organization Admin"})

	rd, err := core.NewProcessor(registry).ProcessResource("pingone_application_role_assignment", a)
	require.NoError(t, err)

	assert.Equal(t, "ra-1", rd.ID)
	assert.Equal(t, "Worker Organization Admin organization", rd.Name)
	assert.Equal(t, "app-w", rd.Attributes["application_id"])
	assert.Equal(t, "role-1", rd.Attributes["role_id"])
	assert.Equal(t, "org-1", rd.Attributes["scope_organization_id"])
	assert.NotContains(t, rd.Attributes, "scope_environment_id")
	assert.NotContains(t, rd.Attributes, "scope_population_id")
	assert.NotContains(t, rd.Attributes, "scope_application_id")
}
