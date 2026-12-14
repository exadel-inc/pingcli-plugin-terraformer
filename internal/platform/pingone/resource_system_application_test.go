package pingone

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFetchSystemApplications_PaginatesAndFiltersSystemTypes(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("cursor") == "" {
			_, _ = fmt.Fprintf(w, `{
				"_embedded": {"applications": [
					{"id": "app-portal", "name": "PingOne Application Portal", "type": "PING_ONE_PORTAL", "enabled": true,
					 "environment": {"id": "env-1"}, "applyDefaultTheme": true,
					 "accessControl": {"role": {"type": "ADMIN_USERS_ONLY"},
					   "group": {"type": "ANY_GROUP", "groups": [{"id": "g-1"}, {"id": "g-2"}]}}},
					{"id": "app-oidc", "name": "My App", "type": "WEB_APP", "enabled": true, "environment": {"id": "env-1"}}
				]},
				"_links": {"next": {"href": "%s/v1/environments/env-1/applications?cursor=2"}}
			}`, srv.URL)
			return
		}
		_, _ = fmt.Fprint(w, `{
			"_embedded": {"applications": [
				{"id": "app-self", "name": "PingOne Self-Service - MyAccount", "type": "PING_ONE_SELF_SERVICE", "enabled": false,
				 "environment": {"id": "env-1"}}
			]},
			"_links": {}
		}`)
	}))
	defer srv.Close()

	result, err := fetchSystemApplications(context.Background(), srv.Client(), srv.URL+"/v1/environments/env-1/applications")
	require.NoError(t, err)
	require.Len(t, result, 2)

	portal := result[0].(*systemApplicationData)
	assert.Equal(t, "app-portal", portal.Id)
	assert.Equal(t, "PING_ONE_PORTAL", portal.Type)
	assert.True(t, portal.Enabled)
	assert.Equal(t, "env-1", portal.Environment.Id)
	require.NotNil(t, portal.ApplyDefaultTheme)
	assert.True(t, *portal.ApplyDefaultTheme)
	assert.Nil(t, portal.EnableDefaultThemeFooter)
	require.NotNil(t, portal.AccessControlRoleType)
	assert.Equal(t, "ADMIN_USERS_ONLY", *portal.AccessControlRoleType)
	require.NotNil(t, portal.AccessControlGroupOptions)
	assert.Equal(t, "ANY_GROUP", portal.AccessControlGroupOptions.Type)
	assert.Equal(t, []string{"g-1", "g-2"}, portal.AccessControlGroupOptions.Groups)

	self := result[1].(*systemApplicationData)
	assert.Equal(t, "app-self", self.Id)
	assert.False(t, self.Enabled)
	assert.Nil(t, self.AccessControlRoleType)
	assert.Nil(t, self.AccessControlGroupOptions)
}

func TestFetchSystemApplications_ErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = fmt.Fprint(w, `{"code":"ACCESS_FAILED"}`)
	}))
	defer srv.Close()

	_, err := fetchSystemApplications(context.Background(), srv.Client(), srv.URL)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unexpected status 403")
}
