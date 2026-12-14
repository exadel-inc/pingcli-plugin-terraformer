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

func TestFetchCustomDomainsFollowsCursor(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/environments/env-1/customDomains", r.URL.Path)
		if r.URL.Query().Get("cursor") == "" {
			_, _ = fmt.Fprintf(w, `{"_embedded":{"customDomains":[{"id":"d1","domainName":"a.example.com","environment":{"id":"env-1"}}]},"_links":{"next":{"href":"%s/environments/env-1/customDomains?cursor=2"}}}`, srv.URL)
			return
		}
		_, _ = fmt.Fprint(w, `{"_embedded":{"customDomains":[{"id":"d2","domainName":"b.example.com","environment":{"id":"env-1"}}]},"_links":{}}`)
	}))
	defer srv.Close()

	got, err := fetchCustomDomains(context.Background(), srv.Client(), srv.URL, "env-1")
	require.NoError(t, err)
	require.Len(t, got, 2)
	first := got[0].(*customDomainData)
	assert.Equal(t, "d1", first.Id)
	assert.Equal(t, "a.example.com", first.DomainName)
	assert.Equal(t, "env-1", first.Environment.Id)
	assert.Equal(t, "d2", got[1].(*customDomainData).Id)
}

func TestFetchCustomDomainsServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = fmt.Fprint(w, `{"message":"denied"}`)
	}))
	defer srv.Close()

	_, err := fetchCustomDomains(context.Background(), srv.Client(), srv.URL, "env-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unexpected status 403")
}
