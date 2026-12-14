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

func TestTrustedEmailDomainResourceRegistered(t *testing.T) {
	h, ok := resourceHandlers["pingone_trusted_email_domain"]
	require.True(t, ok)
	assert.NotNil(t, h.list)
	assert.NotNil(t, h.get)
}

func TestFetchTrustedEmailDomainsFollowsNextLink(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("cursor") == "" {
			_, _ = fmt.Fprintf(w, `{"_embedded":{"emailDomains":[{"id":"d1","domainName":"a.example.com","environment":{"id":"env-1"}}]},"_links":{"next":{"href":%q}}}`, srv.URL+"/emailDomains?cursor=2")
			return
		}
		_, _ = fmt.Fprint(w, `{"_embedded":{"emailDomains":[{"id":"d2","domainName":"b.example.com","environment":{"id":"env-1"}}]},"_links":{}}`)
	}))
	defer srv.Close()

	got, err := fetchTrustedEmailDomains(context.Background(), srv.Client(), srv.URL+"/emailDomains")
	require.NoError(t, err)
	require.Len(t, got, 2)
	first := got[0].(*trustedEmailDomain)
	assert.Equal(t, "d1", first.Id)
	assert.Equal(t, "a.example.com", first.DomainName)
	assert.Equal(t, "env-1", first.Environment.Id)
	assert.Equal(t, "d2", got[1].(*trustedEmailDomain).Id)
}

func TestFetchTrustedEmailDomainsErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	_, err := fetchTrustedEmailDomains(context.Background(), srv.Client(), srv.URL)
	assert.ErrorContains(t, err, "unexpected status 403")
}
