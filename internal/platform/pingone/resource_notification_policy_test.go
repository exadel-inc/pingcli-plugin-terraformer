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

const testNotificationPolicyJSON = `{
	"id": "11111111-1111-1111-1111-111111111111",
	"environment": {"id": "22222222-2222-2222-2222-222222222222"},
	"name": "My Policy",
	"default": false,
	"quotas": [{"type": "USER", "deliveryMethods": ["SMS", "Voice"], "total": 30}],
	"countryLimit": {"type": "ALLOWED", "deliveryMethods": ["SMS"], "countries": ["US", "CA"]},
	"cooldownConfiguration": {
		"email": {"enabled": true, "periods": [{"duration": 30, "timeUnit": "SECONDS"}], "groupBy": "USER_ID", "resendLimit": 5},
		"sms": {"enabled": false}
	}
}`

func TestFetchNotificationPoliciesFollowsNextLink(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("cursor") == "" {
			_, _ = fmt.Fprintf(w, `{"_embedded":{"notificationsPolicies":[%s]},"_links":{"next":{"href":"%s%s?cursor=2"}}}`,
				testNotificationPolicyJSON, srv.URL, r.URL.Path)
			return
		}
		_, _ = fmt.Fprint(w, `{"_embedded":{"notificationsPolicies":[{"id":"33333333-3333-3333-3333-333333333333","name":"Second"}]},"_links":{}}`)
	}))
	defer srv.Close()

	got, err := fetchNotificationPolicies(context.Background(), srv.URL+"/v1/environments/env/notificationsPolicies", srv.Client())
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "My Policy", *got[0].(*notificationPolicy).Name)
	assert.Equal(t, "Second", *got[1].(*notificationPolicy).Name)
}

func TestFetchNotificationPoliciesErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = fmt.Fprint(w, `{"code":"ACCESS_FAILED"}`)
	}))
	defer srv.Close()

	_, err := fetchNotificationPolicies(context.Background(), srv.URL, srv.Client())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "403")
}

func TestNotificationPolicyProcessing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, `{"_embedded":{"notificationsPolicies":[%s]}}`, testNotificationPolicyJSON)
	}))
	defer srv.Close()
	policies, err := fetchNotificationPolicies(context.Background(), srv.URL, srv.Client())
	require.NoError(t, err)
	require.Len(t, policies, 1)

	reg := schema.NewRegistry()
	require.NoError(t, reg.LoadFromFS(definitions.FS, "pingone"))
	rd, err := core.NewProcessor(reg).ProcessResource("pingone_notification_policy", policies[0])
	require.NoError(t, err)

	attrs := rd.Attributes
	assert.Equal(t, "My Policy", attrs["name"])
	assert.Equal(t, false, attrs["default"])
	require.Contains(t, attrs, "quota")
	require.Contains(t, attrs, "country_limit")
	cooldown, ok := attrs["cooldown_configuration"].(map[string]interface{})
	require.True(t, ok, "cooldown_configuration: %#v", attrs["cooldown_configuration"])
	email, ok := cooldown["email"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, true, email["enabled"])
	assert.Equal(t, "USER_ID", email["group_by"])
	assert.NotContains(t, cooldown, "voice")
}
