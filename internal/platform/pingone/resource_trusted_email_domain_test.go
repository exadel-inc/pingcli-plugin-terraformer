package pingone

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/pingidentity/pingone-go-client/pingone"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testDomainID1 = "11111111-1111-1111-1111-111111111111"
	testDomainID2 = "22222222-2222-2222-2222-222222222222"
)

func newTrustedEmailDomainTestClient(t *testing.T, envID uuid.UUID) *Client {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base := fmt.Sprintf("/v1/environments/%s/emailDomains", envID)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == base && r.URL.Query().Get("cursor") == "":
			fmt.Fprintf(w, `{"_embedded":{"emailDomains":[{"id":%q,"domainName":"a.example.com","environment":{"id":%q}}]},"_links":{"next":{"href":%q}}}`,
				testDomainID1, envID, srv.URL+base+"?cursor=2")
		case r.URL.Path == base:
			fmt.Fprintf(w, `{"_embedded":{"emailDomains":[{"id":%q,"domainName":"b.example.com","environment":{"id":%q}}]},"_links":{}}`,
				testDomainID2, envID)
		case r.URL.Path == base+"/"+testDomainID1:
			fmt.Fprintf(w, `{"id":%q,"domainName":"a.example.com","environment":{"id":%q}}`, testDomainID1, envID)
		default:
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"code":"NOT_FOUND"}`)
		}
	}))
	t.Cleanup(srv.Close)

	cfg := pingone.NewConfiguration(nil)
	cfg.Service = nil
	cfg.Servers = pingone.ServerConfigurations{{URL: srv.URL + "/v1"}}
	apiClient, err := pingone.NewAPIClient(context.Background(), cfg)
	require.NoError(t, err)
	return New(apiClient, envID)
}

func TestTrustedEmailDomainResourceRegistered(t *testing.T) {
	assert.True(t, isSupported("pingone_trusted_email_domain"))
}

func TestListTrustedEmailDomainsFollowsCursor(t *testing.T) {
	envID := uuid.New()
	c := newTrustedEmailDomainTestClient(t, envID)

	got, err := c.ListResources(context.Background(), "pingone_trusted_email_domain", envID.String())
	require.NoError(t, err)
	require.Len(t, got, 2)

	first := got[0].(*trustedEmailDomain)
	assert.Equal(t, testDomainID1, first.Id)
	assert.Equal(t, "a.example.com", first.DomainName)
	assert.Equal(t, envID.String(), first.Environment.Id)
	assert.Equal(t, "b.example.com", got[1].(*trustedEmailDomain).DomainName)
}

func TestGetTrustedEmailDomain(t *testing.T) {
	envID := uuid.New()
	c := newTrustedEmailDomainTestClient(t, envID)

	got, err := c.GetResource(context.Background(), "pingone_trusted_email_domain", envID.String(), testDomainID1)
	require.NoError(t, err)
	assert.Equal(t, "a.example.com", got.(*trustedEmailDomain).DomainName)

	_, err = c.GetResource(context.Background(), "pingone_trusted_email_domain", envID.String(), testDomainID2)
	assert.ErrorContains(t, err, "404")

	_, err = c.GetResource(context.Background(), "pingone_trusted_email_domain", envID.String(), "not-a-uuid")
	assert.ErrorContains(t, err, "invalid trusted email domain ID")
}
