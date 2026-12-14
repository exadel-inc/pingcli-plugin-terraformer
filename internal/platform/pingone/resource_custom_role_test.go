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

func TestFetchCustomRoles(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("cursor") == "" {
			_, _ = fmt.Fprintf(w, `{"_embedded":{"roles":[
				{"id":"r1","name":"Role One","type":"CUSTOM","applicableTo":["ENVIRONMENT"],
				 "permissions":[{"id":"permissions:read:users"}],"canBeAssignedBy":[{"id":"r0"}]},
				{"id":"p1","name":"Environment Admin","type":"PLATFORM"}
			]},"_links":{"next":{"href":"%s/roles?cursor=2"}}}`, srv.URL)
			return
		}
		_, _ = fmt.Fprint(w, `{"_embedded":{"roles":[{"id":"r2","name":"Role Two","type":"CUSTOM"}]}}`)
	}))
	defer srv.Close()

	roles, err := fetchCustomRoles(context.Background(), srv.Client(), srv.URL+"/roles", "env-1")
	require.NoError(t, err)
	require.Len(t, roles, 2)

	first := roles[0].(*customRole)
	assert.Equal(t, "r1", first.Id)
	assert.Equal(t, "env-1", first.Environment.Id)
	assert.Equal(t, []string{"ENVIRONMENT"}, first.ApplicableTo)
	assert.Equal(t, []customRoleRef{{Id: "permissions:read:users"}}, first.Permissions)
	assert.Equal(t, []customRoleRef{{Id: "r0"}}, first.CanBeAssignedBy)
	assert.Equal(t, "r2", roles[1].(*customRole).Id)
}

func TestFetchCustomRolesErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	_, err := fetchCustomRoles(context.Background(), srv.Client(), srv.URL, "env-1")
	assert.ErrorContains(t, err, "unexpected status 403")
}

func TestCustomRoleProcessedByDefinition(t *testing.T) {
	registry := schema.NewRegistry()
	require.NoError(t, registry.LoadFromFS(definitions.FS, "pingone"))

	desc := "Reads users"
	role := &customRole{
		Id:              "r1",
		Name:            "User Reader",
		Description:     &desc,
		Type:            "CUSTOM",
		ApplicableTo:    []string{"ENVIRONMENT"},
		CanBeAssignedBy: []customRoleRef{{Id: "r0"}},
		Permissions:     []customRoleRef{{Id: "permissions:read:users"}},
		Environment:     customRoleRef{Id: "env-1"},
	}
	rd, err := core.NewProcessor(registry).ProcessResource("pingone_custom_role", role)
	require.NoError(t, err)

	assert.Equal(t, "r1", rd.ID)
	assert.Equal(t, "User Reader", rd.Attributes["name"])
	assert.Equal(t, "Reads users", rd.Attributes["description"])
	assert.Equal(t, "env-1", rd.Attributes["environment_id"])
	assert.NotEmpty(t, rd.Attributes["applicable_to"])
	assert.NotEmpty(t, rd.Attributes["permissions"])
	assert.NotEmpty(t, rd.Attributes["can_be_assigned_by"])
}
