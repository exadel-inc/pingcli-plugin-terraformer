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

func TestRateLimitConfigurationResourceRegistered(t *testing.T) {
	h, ok := resourceHandlers["pingone_rate_limit_configuration"]
	require.True(t, ok)
	assert.NotNil(t, h.list)
	assert.NotNil(t, h.get)
}

// TestFetchRateLimitConfigurations verifies cursor pagination via _links.next.
func TestFetchRateLimitConfigurations(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/environments/env-1/rateLimitIpConfigs", r.URL.Path)
		if r.URL.Query().Get("cursor") == "" {
			_, _ = fmt.Fprintf(w, `{"_embedded":{"rateLimitIpConfigs":[{"id":"a","type":"WHITELIST","value":"10.0.0.0/8"}]},"_links":{"next":{"href":"%s%s?cursor=2"}}}`, srv.URL, r.URL.Path)
			return
		}
		_, _ = fmt.Fprint(w, `{"_embedded":{"rateLimitIpConfigs":[{"id":"b","type":"WHITELIST","value":"2001:db8::1"}]},"_links":{}}`)
	}))
	defer srv.Close()

	got, err := fetchRateLimitConfigurations(context.Background(), srv.URL+"/v1/environments/env-1/rateLimitIpConfigs", srv.Client())
	require.NoError(t, err)
	assert.Equal(t, []interface{}{
		&rateLimitConfiguration{Id: "a", Type: "WHITELIST", Value: "10.0.0.0/8"},
		&rateLimitConfiguration{Id: "b", Type: "WHITELIST", Value: "2001:db8::1"},
	}, got)
}

func TestFetchRateLimitConfigurationsErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	_, err := fetchRateLimitConfigurations(context.Background(), srv.URL, srv.Client())
	assert.ErrorContains(t, err, "unexpected status 403")
}

// TestRateLimitConfigurationDefinitionProcesses verifies the embedded YAML
// definition maps the local response struct onto Terraform attributes.
func TestRateLimitConfigurationDefinitionProcesses(t *testing.T) {
	reg := schema.NewRegistry()
	require.NoError(t, reg.LoadFromFS(definitions.FS, "pingone"))

	rd, err := core.NewProcessor(reg).ProcessResource("pingone_rate_limit_configuration",
		&rateLimitConfiguration{Id: "a", Type: "WHITELIST", Value: "10.0.0.0/8"})
	require.NoError(t, err)
	assert.Equal(t, "a", rd.ID)
	assert.Equal(t, "10.0.0.0/8", rd.Name)
	assert.Equal(t, "WHITELIST", rd.Attributes["type"])
	assert.Equal(t, "10.0.0.0/8", rd.Attributes["value"])
}
