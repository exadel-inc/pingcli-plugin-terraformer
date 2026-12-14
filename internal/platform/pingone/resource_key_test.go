package pingone

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/pingidentity/pingcli-plugin-terraformer/definitions"
	"github.com/pingidentity/pingcli-plugin-terraformer/internal/core"
	"github.com/pingidentity/pingcli-plugin-terraformer/internal/schema"
)

const keyListJSON = `{"_embedded":{"keys":[{
	"id":"5f3c1b4e-8a51-4b8e-9f3e-0b2a7a1c9d01",
	"environment":{"id":"0d2a7a1c-9d01-4b8e-9f3e-5f3c1b4e8a51"},
	"name":"Signing Key",
	"algorithm":"RSA",
	"keyLength":2048,
	"signatureAlgorithm":"SHA256withRSA",
	"subjectDN":"CN=Signing Key, O=Example",
	"issuerDN":"CN=Signing Key, O=Example",
	"serialNumber":1620308848098,
	"usageType":"SIGNING",
	"validityPeriod":365,
	"default":true,
	"status":"VALID",
	"startsAt":"2025-01-01T00:00:00.000Z",
	"expiresAt":"2026-01-01T00:00:00.000Z"
}]}}`

func TestFetchKeysJSON(t *testing.T) {
	var gotPath, gotAccept string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotAccept = r.URL.Path, r.Header.Get("Accept")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(keyListJSON))
	}))
	defer srv.Close()
	u, err := url.Parse(srv.URL)
	require.NoError(t, err)

	var body struct {
		Embedded struct {
			Keys []keyResponse `json:"keys"`
		} `json:"_embedded"`
	}
	require.NoError(t, fetchKeysJSON(context.Background(), u.Scheme, u.Host, "env-id", "", srv.Client(), &body))
	assert.Equal(t, "/v1/environments/env-id/keys", gotPath)
	assert.Equal(t, "application/json", gotAccept)
	require.Len(t, body.Embedded.Keys, 1)

	reg := schema.NewRegistry()
	require.NoError(t, reg.LoadFromFS(definitions.FS, "pingone"))
	res, err := core.NewProcessor(reg).ProcessResource("pingone_key", &body.Embedded.Keys[0])
	require.NoError(t, err)

	assert.Equal(t, "Signing Key", res.Attributes["name"])
	assert.Equal(t, "SIGNING", res.Attributes["usage_type"])
	assert.Equal(t, "1620308848098", res.Attributes["serial_number"])
	assert.EqualValues(t, 2048, res.Attributes["key_length"])
	assert.EqualValues(t, 365, res.Attributes["validity_period"])
	assert.Equal(t, true, res.Attributes["default"])
	assert.NotContains(t, res.Attributes, "custom_crl")
}

func TestFetchKeysJSONErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"forbidden"}`))
	}))
	defer srv.Close()
	u, err := url.Parse(srv.URL)
	require.NoError(t, err)

	var key keyResponse
	err = fetchKeysJSON(context.Background(), u.Scheme, u.Host, "env-id", "/abc", srv.Client(), &key)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unexpected status 403")
}

func TestGetKeyRejectsInvalidID(t *testing.T) {
	_, err := getKey(context.Background(), &Client{}, "", "../other")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid key ID")
}
