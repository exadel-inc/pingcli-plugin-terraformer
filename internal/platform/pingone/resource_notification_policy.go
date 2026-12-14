package pingone

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/google/uuid"
)

func init() {
	// API client dispatch.
	registerResource("pingone_notification_policy", resourceHandler{
		list: listNotificationPolicies,
		get:  getNotificationPolicy,
	})
}

// Notification policies are read through raw HTTP because pingone-go-client
// (v0.13.x) ships no NotificationsPoliciesApi. Revert to the SDK's
// NotificationsPoliciesApi.ReadAllNotificationsPolicies /
// ReadOneNotificationsPolicy once the client exposes them.
//
// Field names mirror the SDK naming convention so the YAML source_path values
// stay valid when the handler moves to the SDK type.
type notificationPolicy struct {
	Id          *string `json:"id,omitempty"`
	Environment *struct {
		Id *string `json:"id,omitempty"`
	} `json:"environment,omitempty"`
	Name                  *string                                  `json:"name,omitempty"`
	Default               *bool                                    `json:"default,omitempty"`
	Quotas                []notificationPolicyQuota                `json:"quotas,omitempty"`
	CountryLimit          *notificationPolicyCountryLimit          `json:"countryLimit,omitempty"`
	CooldownConfiguration *notificationPolicyCooldownConfiguration `json:"cooldownConfiguration,omitempty"`
}

type notificationPolicyQuota struct {
	Type            *string  `json:"type,omitempty"`
	DeliveryMethods []string `json:"deliveryMethods,omitempty"`
	Total           *int     `json:"total,omitempty"`
	Used            *int     `json:"used,omitempty"`
	Unused          *int     `json:"unused,omitempty"`
}

type notificationPolicyCountryLimit struct {
	Type            *string  `json:"type,omitempty"`
	DeliveryMethods []string `json:"deliveryMethods,omitempty"`
	Countries       []string `json:"countries,omitempty"`
}

type notificationPolicyCooldownConfiguration struct {
	Email    *notificationPolicyCooldown `json:"email,omitempty"`
	Sms      *notificationPolicyCooldown `json:"sms,omitempty"`
	Voice    *notificationPolicyCooldown `json:"voice,omitempty"`
	WhatsApp *notificationPolicyCooldown `json:"whatsApp,omitempty"`
}

type notificationPolicyCooldown struct {
	Enabled *bool `json:"enabled,omitempty"`
	Periods []struct {
		Duration *int    `json:"duration,omitempty"`
		TimeUnit *string `json:"timeUnit,omitempty"`
	} `json:"periods,omitempty"`
	GroupBy     *string `json:"groupBy,omitempty"`
	ResendLimit *int    `json:"resendLimit,omitempty"`
}

type notificationPolicyPage struct {
	Embedded struct {
		NotificationsPolicies []notificationPolicy `json:"notificationsPolicies"`
	} `json:"_embedded"`
	Links struct {
		Next *struct {
			Href string `json:"href"`
		} `json:"next"`
	} `json:"_links"`
}

func notificationPoliciesURL(c *Client) string {
	cfg := c.apiClient.GetConfig()
	scheme := cfg.Scheme
	if scheme == "" {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/v1/environments/%s/notificationsPolicies", scheme, cfg.Host, c.environmentID)
}

func listNotificationPolicies(ctx context.Context, c *Client, _ string) ([]interface{}, error) {
	policies, err := fetchNotificationPolicies(ctx, notificationPoliciesURL(c), c.apiClient.GetConfig().HTTPClient)
	if err != nil {
		return nil, fmt.Errorf("list notification policies: %w", err)
	}
	return policies, nil
}

func getNotificationPolicy(ctx context.Context, c *Client, _ string, resourceID string) (interface{}, error) {
	if _, err := uuid.Parse(resourceID); err != nil {
		return nil, fmt.Errorf("invalid notification policy ID: %w", err)
	}
	var policy notificationPolicy
	if err := getNotificationPolicyJSON(ctx, c.apiClient.GetConfig().HTTPClient, notificationPoliciesURL(c)+"/"+resourceID, &policy); err != nil {
		return nil, fmt.Errorf("get notification policy: %w", err)
	}
	return &policy, nil
}

// fetchNotificationPolicies follows the cursor (_links.next) from listURL and
// returns every policy. The list response carries full policy objects, so no
// per-item GET is needed.
func fetchNotificationPolicies(ctx context.Context, listURL string, httpClient *http.Client) ([]interface{}, error) {
	var result []interface{}
	for next := listURL; next != ""; {
		var page notificationPolicyPage
		if err := getNotificationPolicyJSON(ctx, httpClient, next, &page); err != nil {
			return nil, err
		}
		for i := range page.Embedded.NotificationsPolicies {
			result = append(result, &page.Embedded.NotificationsPolicies[i])
		}
		next = ""
		if page.Links.Next != nil {
			next = page.Links.Next.Href
		}
	}
	return result, nil
}

func getNotificationPolicyJSON(ctx context.Context, httpClient *http.Client, reqURL string, out interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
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
