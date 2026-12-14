package pingone

import (
	"context"
	"fmt"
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

const testCertPEM = "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n"

func TestCertificateResourceRegistered(t *testing.T) {
	h, ok := resourceHandlers["pingone_certificate"]
	require.True(t, ok)
	assert.NotNil(t, h.list)
	assert.NotNil(t, h.get)
}

// newCertificateTestServer serves the list/get JSON endpoints and the PEM
// download. Certificates whose ID is in pemFailIDs return 406 for PEM.
func newCertificateTestServer(t *testing.T, pemFailIDs ...string) certificateEndpoint {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		const base = "/v1/environments/env-1/certificates"
		accept := r.Header.Get("Accept")
		switch {
		case r.URL.Path == base && accept == "application/json":
			_, _ = fmt.Fprint(w, `{"_embedded":{"certificates":[
				{"id":"c1","name":"example.com","serialNumber":"01AB","usageType":"SSL/TLS","environment":{"id":"env-1"}},
				{"id":"c2","name":"example.com","serialNumber":"02CD","usageType":"SIGNING","environment":{"id":"env-1"}}]}}`)
		case r.URL.Path == base+"/c1" && accept == "application/json":
			_, _ = fmt.Fprint(w, `{"id":"c1","name":"example.com","serialNumber":"01AB","usageType":"SSL/TLS","environment":{"id":"env-1"}}`)
		case accept == "application/x-x509-ca-cert":
			for _, id := range pemFailIDs {
				if r.URL.Path == base+"/"+id {
					w.WriteHeader(http.StatusNotAcceptable)
					return
				}
			}
			_, _ = fmt.Fprint(w, testCertPEM)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL)
	require.NoError(t, err)
	return certificateEndpoint{scheme: u.Scheme, host: u.Host, environmentID: "env-1", httpClient: srv.Client()}
}

func TestCertificateEndpointList(t *testing.T) {
	c := &Client{}
	items, err := newCertificateTestServer(t, "c2").list(context.Background(), c)
	require.NoError(t, err)
	require.Len(t, items, 2)

	first := items[0].(*certificateData)
	assert.Equal(t, "c1", first.Id)
	assert.Equal(t, "SSL/TLS", first.UsageType)
	assert.Equal(t, "env-1", first.Environment.Id)
	assert.Equal(t, testCertPEM, first.PemFile)

	second := items[1].(*certificateData)
	assert.Empty(t, second.PemFile)
	require.Len(t, c.Warnings(), 1)
	assert.Contains(t, c.Warnings()[0], "c2")
}

func TestCertificateEndpointGet(t *testing.T) {
	cert, err := newCertificateTestServer(t).get(context.Background(), &Client{}, "c1")
	require.NoError(t, err)
	assert.Equal(t, "01AB", cert.SerialNumber)
	assert.Equal(t, testCertPEM, cert.PemFile)
}

func TestCertificateEndpointGetNotFound(t *testing.T) {
	_, err := newCertificateTestServer(t).get(context.Background(), &Client{}, "missing")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unexpected status 404")
}

// TestCertificateDefinitionProcessing runs the embedded certificate.yaml
// against the handler's struct to confirm every source_path resolves.
func TestCertificateDefinitionProcessing(t *testing.T) {
	reg := schema.NewRegistry()
	require.NoError(t, reg.LoadFromFS(definitions.FS, "pingone"))

	rd, err := core.NewProcessor(reg).ProcessResource("pingone_certificate", &certificateData{
		Id:           "c1",
		Name:         "example.com",
		SerialNumber: "01AB",
		UsageType:    "SSL/TLS",
		Environment:  certificateEnvironmentData{Id: "env-1"},
		PemFile:      testCertPEM,
	})
	require.NoError(t, err)
	assert.Equal(t, "c1", rd.ID)
	assert.Equal(t, "example.com", rd.Name)
	assert.Equal(t, "SSL/TLS", rd.Attributes["usage_type"])
	assert.Equal(t, "env-1", rd.Attributes["environment_id"])
	assert.Equal(t, testCertPEM, rd.Attributes["pem_file"])
	assert.Equal(t, "01AB", rd.Attributes["serial_number"])
}
