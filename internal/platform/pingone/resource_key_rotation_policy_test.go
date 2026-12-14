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

func TestFetchKeyRotationPoliciesFollowsNextLink(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.RawQuery {
		case "":
			_, _ = fmt.Fprintf(w, `{"_embedded":{"keyRotationPolicies":[{"id":"p1","name":"One","keyLength":2048}]},"_links":{"next":{"href":"%s/policies?cursor=2"}}}`, srv.URL)
		case "cursor=2":
			_, _ = fmt.Fprint(w, `{"_embedded":{"keyRotationPolicies":[{"id":"p2","name":"Two","keyLength":4096}]},"_links":{}}`)
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()

	got, err := fetchKeyRotationPolicies(context.Background(), srv.URL+"/policies", srv.Client())
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "p1", got[0].(*keyRotationPolicy).Id)
	assert.Equal(t, int32(4096), got[1].(*keyRotationPolicy).KeyLength)
}

func TestFetchKeyRotationPoliciesRejectsForeignNextHost(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `{"_embedded":{"keyRotationPolicies":[]},"_links":{"next":{"href":"https://evil.example/policies"}}}`)
	}))
	defer srv.Close()

	_, err := fetchKeyRotationPolicies(context.Background(), srv.URL+"/policies", srv.Client())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not match API host")
}

func TestFetchKeyRotationPoliciesErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	_, err := fetchKeyRotationPolicies(context.Background(), srv.URL+"/policies", srv.Client())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unexpected status 403")
}

func TestKeyRotationPolicyProcessedByDefinition(t *testing.T) {
	reg := schema.NewRegistry()
	require.NoError(t, reg.LoadFromFS(definitions.FS, "pingone"))

	rotation := int32(90)
	current := "k1"
	policy := &keyRotationPolicy{
		Id:                 "p1",
		Name:               "Signing Policy",
		Algorithm:          "RSA",
		KeyLength:          2048,
		SignatureAlgorithm: "SHA256withRSA",
		SubjectDN:          "CN=example",
		UsageType:          "SIGNING",
		RotationPeriod:     &rotation,
		CurrentKeyId:       &current,
	}

	data, err := core.NewProcessor(reg).ProcessResource("pingone_key_rotation_policy", policy)
	require.NoError(t, err)
	assert.Equal(t, "p1", data.ID)
	assert.Equal(t, "Signing Policy", data.Name)
	assert.Equal(t, "RSA", data.Attributes["algorithm"])
	assert.EqualValues(t, 2048, data.Attributes["key_length"])
	assert.Equal(t, "SHA256withRSA", data.Attributes["signature_algorithm"])
	assert.Equal(t, "CN=example", data.Attributes["subject_dn"])
	assert.Equal(t, "SIGNING", data.Attributes["usage_type"])
	assert.EqualValues(t, 90, data.Attributes["rotation_period"])
	assert.NotContains(t, data.Attributes, "validity_period")
}
