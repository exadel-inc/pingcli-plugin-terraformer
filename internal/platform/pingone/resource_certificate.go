package pingone

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// certificateData is the locally-defined response shape for the PingOne
// certificates endpoint, matching the source_path values in certificate.yaml.
//
// The SDK is not used because pingone-go-client v0.13.x does not ship a
// CertificateManagementApi. Revert to the SDK (GetCertificates /
// GetCertificate) once it exposes one.
type certificateData struct {
	Id           string                     `json:"id"`
	Name         string                     `json:"name"`
	SerialNumber string                     `json:"serialNumber"`
	UsageType    string                     `json:"usageType"`
	Environment  certificateEnvironmentData `json:"environment"`
	// PemFile is not part of the JSON body; it is filled from a second
	// request that asks for the certificate data in PEM form.
	PemFile string `json:"-"`
}

type certificateEnvironmentData struct {
	Id string `json:"id"`
}

func init() {
	registerResource("pingone_certificate", resourceHandler{
		list: listCertificates,
		get:  getCertificate,
	})
}

// certificateEndpoint holds the connection parameters for the certificates
// API so tests can point it at an httptest.Server.
type certificateEndpoint struct {
	scheme, host, environmentID string
	httpClient                  *http.Client
}

func newCertificateEndpoint(c *Client) certificateEndpoint {
	cfg := c.apiClient.GetConfig()
	scheme := cfg.Scheme
	if scheme == "" {
		scheme = "https"
	}
	return certificateEndpoint{scheme: scheme, host: cfg.Host, environmentID: c.environmentID.String(), httpClient: cfg.HTTPClient}
}

func listCertificates(ctx context.Context, c *Client, _ string) ([]interface{}, error) {
	certs, err := newCertificateEndpoint(c).list(ctx, c)
	if err != nil {
		return nil, fmt.Errorf("list certificates: %w", err)
	}
	return certs, nil
}

func getCertificate(ctx context.Context, c *Client, _ string, resourceID string) (interface{}, error) {
	cert, err := newCertificateEndpoint(c).get(ctx, c, resourceID)
	if err != nil {
		return nil, fmt.Errorf("get certificate %s: %w", resourceID, err)
	}
	return cert, nil
}

func (e certificateEndpoint) list(ctx context.Context, w *Client) ([]interface{}, error) {
	body, err := e.fetch(ctx, "", "application/json")
	if err != nil {
		return nil, err
	}
	var page struct {
		Embedded struct {
			Certificates []certificateData `json:"certificates"`
		} `json:"_embedded"`
	}
	if err := json.Unmarshal(body, &page); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}
	out := make([]interface{}, 0, len(page.Embedded.Certificates))
	for i := range page.Embedded.Certificates {
		cert := &page.Embedded.Certificates[i]
		e.fillPEM(ctx, w, cert)
		out = append(out, cert)
	}
	return out, nil
}

func (e certificateEndpoint) get(ctx context.Context, w *Client, id string) (*certificateData, error) {
	body, err := e.fetch(ctx, "/"+id, "application/json")
	if err != nil {
		return nil, err
	}
	var cert certificateData
	if err := json.Unmarshal(body, &cert); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}
	e.fillPEM(ctx, w, &cert)
	return &cert, nil
}

// fillPEM downloads the certificate body in PEM form. The JSON representation
// carries metadata only, while the provider requires pem_file to recreate the
// certificate. A failure is reported as a warning rather than aborting the
// export: pem_file is variable-eligible, so the user can still supply it.
func (e certificateEndpoint) fillPEM(ctx context.Context, w *Client, cert *certificateData) {
	body, err := e.fetch(ctx, "/"+cert.Id, "application/x-x509-ca-cert")
	if err != nil {
		w.AddWarning(fmt.Sprintf("certificate %s (%s): could not download PEM data, pem_file must be supplied manually: %v", cert.Id, cert.Name, err))
		return
	}
	cert.PemFile = string(body)
}

func (e certificateEndpoint) fetch(ctx context.Context, suffix, accept string) ([]byte, error) {
	reqURL := fmt.Sprintf("%s://%s/v1/environments/%s/certificates%s", e.scheme, e.host, e.environmentID, suffix)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Accept", accept)

	resp, err := e.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("execute request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %d: %s", resp.StatusCode, string(body))
	}
	return body, nil
}
