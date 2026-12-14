package pingone

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/pingidentity/pingcli-plugin-terraformer/definitions"
	"github.com/pingidentity/pingcli-plugin-terraformer/internal/core"
	"github.com/pingidentity/pingcli-plugin-terraformer/internal/formatters/hcl"
	"github.com/pingidentity/pingcli-plugin-terraformer/internal/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const idpAttrTestEnv = "env-1"

// newIdpAttrServer serves two identity providers, the first paginated across
// two attribute pages, and single-item GETs.
func newIdpAttrServer(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	var srv *httptest.Server
	prefix := "/v1/environments/" + idpAttrTestEnv + "/identityProviders"
	attr := func(id, idp, name string) string {
		return fmt.Sprintf(`{"id":%q,"name":%q,"value":"${providerAttributes.%s}","update":"EMPTY_ONLY","mappingType":"CUSTOM","environment":{"id":%q},"identityProvider":{"id":%q}}`,
			id, name, name, idpAttrTestEnv, idp)
	}

	mux.HandleFunc(prefix, func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `{"_embedded":{"identityProviders":[{"id":"idp-1","name":"Google"},{"id":"idp-2","name":"Okta"}]}}`)
	})
	mux.HandleFunc(prefix+"/idp-1", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `{"id":"idp-1","name":"Google"}`)
	})
	mux.HandleFunc(prefix+"/idp-1/attributes", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("cursor") == "2" {
			_, _ = fmt.Fprintf(w, `{"_embedded":{"attributes":[%s]}}`, attr("a2", "idp-1", "email"))
			return
		}
		_, _ = fmt.Fprintf(w, `{"_embedded":{"attributes":[%s]},"_links":{"next":{"href":%q}}}`,
			attr("a1", "idp-1", "username"), srv.URL+prefix+"/idp-1/attributes?cursor=2")
	})
	mux.HandleFunc(prefix+"/idp-1/attributes/a1", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, attr("a1", "idp-1", "username"))
	})
	mux.HandleFunc(prefix+"/idp-2/attributes", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, `{"_embedded":{"attributes":[%s]}}`, attr("b1", "idp-2", "username"))
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchIdentityProviderAttributes(t *testing.T) {
	srv := newIdpAttrServer(t)

	got, err := fetchIdentityProviderAttributes(context.Background(), srv.Client(), srv.URL+"/v1", idpAttrTestEnv)
	require.NoError(t, err)
	require.Len(t, got, 3)

	first := got[0].(*identityProviderAttributeData)
	assert.Equal(t, "a1", first.Id)
	assert.Equal(t, "username", first.Name)
	assert.Equal(t, "${providerAttributes.username}", first.Value)
	assert.Equal(t, "EMPTY_ONLY", first.Update)
	assert.Equal(t, "CUSTOM", first.MappingType)
	assert.Equal(t, idpAttrTestEnv, first.Environment.Id)
	assert.Equal(t, identityProviderRef{Id: "idp-1", Name: "Google"}, first.IdentityProvider)

	assert.Equal(t, "a2", got[1].(*identityProviderAttributeData).Id, "second page must be followed")
	third := got[2].(*identityProviderAttributeData)
	assert.Equal(t, "b1", third.Id)
	assert.Equal(t, identityProviderRef{Id: "idp-2", Name: "Okta"}, third.IdentityProvider)
}

func TestFetchIdentityProviderAttributes_ErrorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = fmt.Fprint(w, `{"code":"ACCESS_FAILED"}`)
	}))
	defer srv.Close()

	_, err := fetchIdentityProviderAttributes(context.Background(), srv.Client(), srv.URL+"/v1", idpAttrTestEnv)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unexpected status 403")
}

// TestIdentityProviderAttributeDefinition runs the embedded YAML definition over
// the handler's data struct, so source_path drift fails here, and checks the
// HCL output escapes the provider placeholder expression.
func TestIdentityProviderAttributeDefinition(t *testing.T) {
	reg := schema.NewRegistry()
	require.NoError(t, reg.LoadFromFS(definitions.FS, "pingone"))
	def, err := reg.Get("pingone_identity_provider_attribute")
	require.NoError(t, err)

	data := &identityProviderAttributeData{
		Id:               "a1",
		Name:             "username",
		Value:            "${providerAttributes.username}",
		Update:           "EMPTY_ONLY",
		MappingType:      "CORE",
		Environment:      idpAttributeRef{Id: idpAttrTestEnv},
		IdentityProvider: identityProviderRef{Id: "idp-1", Name: "Google"},
	}
	processed, err := core.NewProcessor(reg).ProcessResourceList("pingone_identity_provider_attribute", []interface{}{data})
	require.NoError(t, err)
	require.Len(t, processed, 1)
	rd := processed[0]
	assert.Equal(t, "idp-1", rd.Attributes["identity_provider_id"])
	assert.Equal(t, "Google", rd.Attributes["identity_provider_name"])

	f := hcl.NewFormatter()
	out, err := f.Format(rd, def, hcl.FormatOptions{})
	require.NoError(t, err)
	assert.Contains(t, out, `resource "pingone_identity_provider_attribute" "pingcli__Google_username"`)
	assert.Contains(t, out, `"$${providerAttributes.username}"`)
	assert.Contains(t, out, `"EMPTY_ONLY"`)
	assert.NotContains(t, out, "mapping_type")
	assert.NotContains(t, out, "identity_provider_name")

	imp, err := f.FormatImportBlock(rd, def, idpAttrTestEnv)
	require.NoError(t, err)
	assert.Contains(t, imp, idpAttrTestEnv+"/idp-1/a1")
}

func TestFetchIdentityProviderAttribute(t *testing.T) {
	srv := newIdpAttrServer(t)

	got, err := fetchIdentityProviderAttribute(context.Background(), srv.Client(), srv.URL+"/v1", idpAttrTestEnv, "idp-1/a1")
	require.NoError(t, err)
	assert.Equal(t, "a1", got.Id)
	assert.Equal(t, identityProviderRef{Id: "idp-1", Name: "Google"}, got.IdentityProvider)

	_, err = fetchIdentityProviderAttribute(context.Background(), srv.Client(), srv.URL+"/v1", idpAttrTestEnv, "a1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "identityProviderID/attributeID")
}
