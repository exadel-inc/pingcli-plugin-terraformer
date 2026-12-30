package pingone

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAgreementResourceRegistered(t *testing.T) {
	h, ok := resourceHandlers["pingone_agreement"]
	require.True(t, ok)
	assert.NotNil(t, h.list)
	assert.NotNil(t, h.get)
}

func TestFetchAgreementsFollowsCursor(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("cursor") == "" {
			_, _ = w.Write([]byte(`{"_embedded":{"agreements":[{"id":"a1","environment":{"id":"env-1"},"name":"Terms","description":"d","reconsentPeriodDays":30}]},"_links":{"next":{"href":"` + srv.URL + `/agreements?cursor=2"}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"_embedded":{"agreements":[{"id":"a2","environment":{"id":"env-1"},"name":"Privacy"}]},"_links":{}}`))
	}))
	defer srv.Close()

	got, err := fetchAgreements(context.Background(), srv.Client(), srv.URL+"/agreements")
	require.NoError(t, err)
	require.Len(t, got, 2)

	first := got[0].(*agreementData)
	assert.Equal(t, "a1", first.Id)
	assert.Equal(t, "env-1", first.Environment.Id)
	assert.Equal(t, "Terms", first.Name)
	require.NotNil(t, first.Description)
	assert.Equal(t, "d", *first.Description)
	require.NotNil(t, first.ReconsentPeriodDays)
	assert.Equal(t, 30.0, *first.ReconsentPeriodDays)

	second := got[1].(*agreementData)
	assert.Equal(t, "Privacy", second.Name)
	assert.Nil(t, second.Description)
	assert.Nil(t, second.ReconsentPeriodDays)
}

func TestFetchAgreementsErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	_, err := fetchAgreements(context.Background(), srv.Client(), srv.URL)
	require.ErrorIs(t, err, errAccessDenied)
}
