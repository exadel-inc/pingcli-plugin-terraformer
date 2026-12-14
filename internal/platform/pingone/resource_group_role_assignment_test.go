package pingone

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pingidentity/pingcli-plugin-terraformer/internal/core"
	"github.com/pingidentity/pingcli-plugin-terraformer/internal/schema"
)

func newGroupRoleAssignmentServer(t *testing.T) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.RequestURI() {
		case "/v1/roles":
			_, _ = fmt.Fprint(w, `{"_embedded":{"roles":[{"id":"role-1","name":"Identity Data Admin"}]}}`)
		case "/v1/environments/env-1/groups":
			_, _ = fmt.Fprintf(w, `{"_embedded":{"groups":[{"id":"grp-1","name":"Admins"}]},
				"_links":{"next":{"href":"%s/v1/environments/env-1/groups?cursor=2"}}}`, srv.URL)
		case "/v1/environments/env-1/groups?cursor=2":
			_, _ = fmt.Fprint(w, `{"_embedded":{"groups":[{"id":"grp-2","name":"Ops"}]}}`)
		case "/v1/environments/env-1/groups/grp-1/roleAssignments":
			_, _ = fmt.Fprint(w, `{"_embedded":{"roleAssignments":[
				{"id":"ra-1","role":{"id":"role-1"},"scope":{"id":"pop-1","type":"POPULATION"}},
				{"id":"ra-2","role":{"id":"role-1"},"scope":{"id":"env-9","type":"ENVIRONMENT"}},
				{"id":"ra-3","role":{"id":"role-1"},"scope":{"id":"x","type":"UNKNOWN"}}]}}`)
		case "/v1/environments/env-1/groups/grp-2/roleAssignments":
			_, _ = fmt.Fprint(w, `{"_embedded":{"roleAssignments":[
				{"id":"ra-4","role":{"id":"role-1"},"scope":{"id":"app-1","type":"APPLICATION"}}]}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchGroupRoleAssignments(t *testing.T) {
	srv := newGroupRoleAssignmentServer(t)

	result, warnings, err := fetchGroupRoleAssignments(context.Background(), srv.URL+"/v1", "env-1", srv.Client())
	require.NoError(t, err)
	require.Len(t, result, 3)
	require.Len(t, warnings, 1)
	assert.Contains(t, warnings[0], "ra-3")

	pop := result[0].(*groupRoleAssignmentData)
	assert.Equal(t, "ra-1", pop.Id)
	assert.Equal(t, "grp-1", pop.GroupId)
	assert.Equal(t, "Admins", pop.GroupName)
	assert.Equal(t, "Identity Data Admin", pop.RoleName)
	require.NotNil(t, pop.ScopePopulationId)
	assert.Equal(t, "pop-1", *pop.ScopePopulationId)
	assert.Nil(t, pop.ScopeEnvironmentId)

	env := result[1].(*groupRoleAssignmentData)
	require.NotNil(t, env.ScopeEnvironmentId)
	assert.Equal(t, "env-9", *env.ScopeEnvironmentId)

	app := result[2].(*groupRoleAssignmentData)
	assert.Equal(t, "grp-2", app.GroupId, "second page of groups must be followed")
	require.NotNil(t, app.ScopeApplicationId)
	assert.Equal(t, "app-1", *app.ScopeApplicationId)
}

func TestFetchGroupRoleAssignments_ErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = fmt.Fprint(w, `{"message":"forbidden"}`)
	}))
	defer srv.Close()

	_, _, err := fetchGroupRoleAssignments(context.Background(), srv.URL+"/v1", "env-1", srv.Client())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unexpected status 403")
}

func TestGroupRoleAssignment_ProcessedByDefinition(t *testing.T) {
	registry := schema.NewRegistry()
	require.NoError(t, registry.LoadPlatform("../../../definitions", "pingone"))

	scope := "pop-1"
	rd, err := core.NewProcessor(registry).ProcessResource("pingone_group_role_assignment", &groupRoleAssignmentData{
		Id:                "ra-1",
		GroupId:           "grp-1",
		GroupName:         "Admins",
		RoleId:            "role-1",
		RoleName:          "Identity Data Admin",
		ScopeType:         "POPULATION",
		ScopePopulationId: &scope,
	})
	require.NoError(t, err)

	assert.Equal(t, "ra-1", rd.ID)
	assert.Equal(t, "Admins", rd.Name)
	assert.Equal(t, "grp-1", rd.Attributes["group_id"])
	assert.Equal(t, "role-1", rd.Attributes["role_id"])
	assert.Equal(t, "pop-1", rd.Attributes["scope_population_id"])
	assert.NotContains(t, rd.Attributes, "scope_environment_id")
	assert.NotContains(t, rd.Attributes, "scope_application_id")
}
