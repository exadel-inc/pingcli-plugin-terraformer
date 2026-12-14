package pingone

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/google/uuid"
)

// The PingOne Keys API (Certificate Management) is not exposed by
// pingone-go-client v0.13.x, so pingone_key is fetched over raw HTTP through
// the SDK's authenticated client, decoding into keyResponse below.
// TODO: Switch to CertificateManagementApi.GetKeys/GetKey once the SDK ships them.

func init() {
	registerResource("pingone_key", resourceHandler{
		list: listKeys,
		get:  getKey,
	})
}

// keyResponse mirrors the Keys API response. The API returns metadata only —
// no private key material.
type keyResponse struct {
	Id          *string `json:"id"`
	Environment *struct {
		Id *string `json:"id"`
	} `json:"environment"`
	Name               *string      `json:"name"`
	Algorithm          *string      `json:"algorithm"`
	KeyLength          *int64       `json:"keyLength"`
	SignatureAlgorithm *string      `json:"signatureAlgorithm"`
	SubjectDN          *string      `json:"subjectDN"`
	IssuerDN           *string      `json:"issuerDN"`
	SerialNumber       *json.Number `json:"serialNumber"`
	UsageType          *string      `json:"usageType"`
	ValidityPeriod     *int64       `json:"validityPeriod"`
	Default            *bool        `json:"default"`
	CustomCRL          *string      `json:"customCRL"`
	Status             *string      `json:"status"`
	StartsAt           *string      `json:"startsAt"`
	ExpiresAt          *string      `json:"expiresAt"`
}

func listKeys(ctx context.Context, c *Client, _ string) ([]interface{}, error) {
	var body struct {
		Embedded struct {
			Keys []keyResponse `json:"keys"`
		} `json:"_embedded"`
	}
	if err := getKeysJSON(ctx, c, "", &body); err != nil {
		return nil, fmt.Errorf("list keys: %w", err)
	}
	result := make([]interface{}, 0, len(body.Embedded.Keys))
	for i := range body.Embedded.Keys {
		result = append(result, &body.Embedded.Keys[i])
	}
	return result, nil
}

func getKey(ctx context.Context, c *Client, _ string, resourceID string) (interface{}, error) {
	keyID, err := uuid.Parse(resourceID)
	if err != nil {
		return nil, fmt.Errorf("invalid key ID: %w", err)
	}
	var key keyResponse
	if err := getKeysJSON(ctx, c, "/"+keyID.String(), &key); err != nil {
		return nil, fmt.Errorf("get key: %w", err)
	}
	return &key, nil
}

func getKeysJSON(ctx context.Context, c *Client, suffix string, out interface{}) error {
	cfg := c.apiClient.GetConfig()
	scheme := cfg.Scheme
	if scheme == "" {
		scheme = "https"
	}
	return fetchKeysJSON(ctx, scheme, cfg.Host, c.environmentID.String(), suffix, cfg.HTTPClient, out)
}

// fetchKeysJSON is the testable core of getKeysJSON: it GETs
// /v1/environments/{envID}/keys{suffix} and decodes the JSON body into out.
func fetchKeysJSON(ctx context.Context, scheme, host, environmentID, suffix string, httpClient *http.Client, out interface{}) error {
	reqURL := fmt.Sprintf("%s://%s/v1/environments/%s/keys%s", scheme, host, environmentID, suffix)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	// The keys endpoint can also serve PEM/PKCS#7; request the JSON metadata.
	req.Header.Set("Accept", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("execute request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d: %s", resp.StatusCode, string(body))
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("parse response: %w", err)
	}
	return nil
}
