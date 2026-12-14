package pingone

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLanguageResourceRegistered(t *testing.T) {
	h, ok := resourceHandlers["pingone_language"]
	require.True(t, ok)
	assert.NotNil(t, h.list)
	assert.NotNil(t, h.get)
}

// TestFetchLanguages verifies cursor pagination and that only customer-added
// languages are returned.
func TestFetchLanguages(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		w.Header().Set("Content-Type", "application/json")
		page := map[string]any{"_links": map[string]any{}}
		if r.URL.Query().Get("cursor") == "" {
			page["_embedded"] = map[string]any{"languages": []any{
				map[string]any{"id": "lang-en", "locale": "en", "name": "English", "customerAdded": false},
				map[string]any{"id": "lang-cy", "locale": "cy", "name": "Welsh", "customerAdded": true,
					"environment": map[string]any{"id": "env-1"}},
			}}
			page["_links"] = map[string]any{"next": map[string]any{"href": srv.URL + "/languages?cursor=2"}}
		} else {
			page["_embedded"] = map[string]any{"languages": []any{
				map[string]any{"id": "lang-ga", "locale": "ga", "name": "Irish", "customerAdded": true},
			}}
		}
		_ = json.NewEncoder(w).Encode(page)
	}))
	defer srv.Close()

	got, err := fetchLanguages(context.Background(), srv.Client(), srv.URL+"/languages")
	require.NoError(t, err)
	require.Len(t, got, 2)

	first := got[0].(*languageData)
	assert.Equal(t, "lang-cy", first.Id)
	assert.Equal(t, "cy", first.Locale)
	assert.Equal(t, "env-1", first.Environment.Id)
	assert.Equal(t, "lang-ga", got[1].(*languageData).Id)
}

func TestFetchLanguagesErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	_, err := fetchLanguages(context.Background(), srv.Client(), srv.URL+"/languages")
	require.ErrorIs(t, err, errAccessDenied)
}
