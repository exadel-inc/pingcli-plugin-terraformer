package pingone

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/google/uuid"
	"github.com/pingidentity/pingone-go-client/pingone"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testPropagationEnvID  = "11111111-1111-1111-1111-111111111111"
	testPropagationPlanID = "22222222-2222-2222-2222-222222222222"
)

func newIdentityPropagationPlanTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	srvURL, err := url.Parse(srv.URL)
	require.NoError(t, err)

	cfg := pingone.NewConfiguration(nil)
	cfg.Service = nil
	cfg.HTTPClient = srv.Client()
	cfg.Host = srvURL.Host
	cfg.Scheme = srvURL.Scheme
	apiClient, err := pingone.NewAPIClient(context.Background(), cfg)
	require.NoError(t, err)
	return New(apiClient, uuid.MustParse(testPropagationEnvID))
}

func TestIdentityPropagationPlanResourceRegistered(t *testing.T) {
	h, ok := resourceHandlers["pingone_identity_propagation_plan"]
	assert.True(t, ok)
	assert.NotNil(t, h.list)
	assert.NotNil(t, h.get)
}

func TestListIdentityPropagationPlansFollowsNextLink(t *testing.T) {
	basePath := "/v1/environments/" + testPropagationEnvID + "/propagation/plans"
	var serverURL string
	c := newIdentityPropagationPlanTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, basePath, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("cursor") == "" {
			_, _ = w.Write([]byte(`{"_embedded":{"plans":[{"id":"` + testPropagationPlanID + `","name":"Plan A","environment":{"id":"` + testPropagationEnvID + `"}}]},"_links":{"next":{"href":"` + serverURL + basePath + `?cursor=abc"}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"_embedded":{"plans":[{"id":"33333333-3333-3333-3333-333333333333","name":"Plan B","environment":{"id":"` + testPropagationEnvID + `"}}]},"_links":{}}`))
	})
	cfg := c.apiClient.GetConfig()
	serverURL = cfg.Scheme + "://" + cfg.Host

	items, err := listIdentityPropagationPlans(context.Background(), c, testPropagationEnvID)
	require.NoError(t, err)
	require.Len(t, items, 2)
	first := items[0].(*identityPropagationPlan)
	assert.Equal(t, testPropagationPlanID, first.Id)
	assert.Equal(t, "Plan A", first.Name)
	assert.Equal(t, testPropagationEnvID, first.Environment.Id)
	assert.Equal(t, "Plan B", items[1].(*identityPropagationPlan).Name)
}

func TestGetIdentityPropagationPlan(t *testing.T) {
	c := newIdentityPropagationPlanTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/environments/"+testPropagationEnvID+"/propagation/plans/"+testPropagationPlanID, r.URL.Path)
		_, _ = w.Write([]byte(`{"id":"` + testPropagationPlanID + `","name":"Plan A","environment":{"id":"` + testPropagationEnvID + `"}}`))
	})

	got, err := getIdentityPropagationPlan(context.Background(), c, testPropagationEnvID, testPropagationPlanID)
	require.NoError(t, err)
	plan := got.(*identityPropagationPlan)
	assert.Equal(t, "Plan A", plan.Name)
	assert.Equal(t, testPropagationEnvID, plan.Environment.Id)
}

func TestGetIdentityPropagationPlanErrors(t *testing.T) {
	c := newIdentityPropagationPlanTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"code":"NOT_FOUND"}`, http.StatusNotFound)
	})

	_, err := getIdentityPropagationPlan(context.Background(), c, testPropagationEnvID, "not-a-uuid")
	assert.ErrorContains(t, err, "invalid identity propagation plan ID")

	_, err = getIdentityPropagationPlan(context.Background(), c, testPropagationEnvID, testPropagationPlanID)
	assert.ErrorContains(t, err, "404")
}
