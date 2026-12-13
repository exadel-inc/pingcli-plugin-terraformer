package pingone

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/google/uuid"
	"github.com/pingidentity/pingone-go-client/pingone"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testCustomDomainEnvID = "11111111-1111-1111-1111-111111111111"
	testCustomDomainID1   = "22222222-2222-2222-2222-222222222222"
	testCustomDomainID2   = "33333333-3333-3333-3333-333333333333"
)

func newCustomDomainTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	require.NoError(t, err)

	cfg := pingone.NewConfiguration(nil)
	cfg.Service = nil
	cfg.HTTPClient = srv.Client()
	cfg.Host = u.Host
	cfg.Scheme = u.Scheme
	apiClient, err := pingone.NewAPIClient(context.Background(), cfg)
	require.NoError(t, err)
	return New(apiClient, uuid.MustParse(testCustomDomainEnvID))
}

func customDomainJSON(id, name string) string {
	return fmt.Sprintf(`{"id":%q,"domainName":%q,"status":"ACTIVE","environment":{"id":%q}}`, id, name, testCustomDomainEnvID)
}

func TestCustomDomainResourceRegistered(t *testing.T) {
	h, ok := resourceHandlers["pingone_custom_domain"]
	assert.True(t, ok)
	assert.NotNil(t, h.list)
	assert.NotNil(t, h.get)
}

func TestListCustomDomainsFollowsNextLink(t *testing.T) {
	var c *Client
	c = newCustomDomainTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/environments/"+testCustomDomainEnvID+"/customDomains", r.URL.Path)
		if r.URL.Query().Get("cursor") == "" {
			next, _ := customDomainsURL(r.Context(), c, "?cursor=2")
			fmt.Fprintf(w, `{"_links":{"next":{"href":%q}},"_embedded":{"customDomains":[%s]}}`, next, customDomainJSON(testCustomDomainID1, "auth.example.com"))
			return
		}
		fmt.Fprintf(w, `{"_embedded":{"customDomains":[%s]}}`, customDomainJSON(testCustomDomainID2, "login.example.com"))
	})

	got, err := listCustomDomains(context.Background(), c, testCustomDomainEnvID)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, &customDomainData{Id: testCustomDomainID1, DomainName: "auth.example.com", Environment: customDomainEnvironment{Id: testCustomDomainEnvID}}, got[0])
	assert.Equal(t, "login.example.com", got[1].(*customDomainData).DomainName)
}

func TestGetCustomDomain(t *testing.T) {
	c := newCustomDomainTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/environments/"+testCustomDomainEnvID+"/customDomains/"+testCustomDomainID1, r.URL.Path)
		fmt.Fprint(w, customDomainJSON(testCustomDomainID1, "auth.example.com"))
	})

	got, err := getCustomDomain(context.Background(), c, testCustomDomainEnvID, testCustomDomainID1)
	require.NoError(t, err)
	assert.Equal(t, "auth.example.com", got.(*customDomainData).DomainName)
}

func TestGetCustomDomainErrors(t *testing.T) {
	c := newCustomDomainTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"code":"NOT_FOUND"}`, http.StatusNotFound)
	})

	_, err := getCustomDomain(context.Background(), c, testCustomDomainEnvID, testCustomDomainID1)
	assert.ErrorContains(t, err, "404")

	_, err = getCustomDomain(context.Background(), c, testCustomDomainEnvID, "not-a-uuid")
	assert.ErrorContains(t, err, "invalid custom domain ID")
}
