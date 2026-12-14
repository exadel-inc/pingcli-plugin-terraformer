package pingone

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/pingidentity/pingcli-plugin-terraformer/definitions"
	"github.com/pingidentity/pingcli-plugin-terraformer/internal/core"
	"github.com/pingidentity/pingcli-plugin-terraformer/internal/schema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFetchIdentityPropagationPlans(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("cursor") {
		case "":
			_, _ = fmt.Fprintf(w, `{"_embedded":{"plans":[{"id":"p1","name":"Plan One","environment":{"id":"env"}}]},"_links":{"next":{"href":"%s/plans?cursor=2"}}}`, srv.URL)
		case "2":
			_, _ = fmt.Fprint(w, `{"_embedded":{"plans":[{"id":"p2","name":"Plan Two","environment":{"id":"env"}}]},"_links":{}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	got, err := fetchIdentityPropagationPlans(context.Background(), srv.Client(), srv.URL+"/plans")
	require.NoError(t, err)
	require.Len(t, got, 2)
	first := got[0].(*identityPropagationPlan)
	assert.Equal(t, "p1", first.Id)
	assert.Equal(t, "Plan One", first.Name)
	assert.Equal(t, "env", first.Environment.Id)
	assert.Equal(t, "p2", got[1].(*identityPropagationPlan).Id)
}

func TestFetchIdentityPropagationPlansError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	_, err := fetchIdentityPropagationPlans(context.Background(), srv.Client(), srv.URL)
	assert.ErrorContains(t, err, "unexpected status 403")
}

func TestIdentityPropagationPlanDefinitionProcessesHandlerOutput(t *testing.T) {
	registry := schema.NewRegistry()
	require.NoError(t, registry.LoadFromFS(definitions.FS, "pingone"))

	plan := &identityPropagationPlan{Id: "p1", Name: "Plan One"}
	plan.Environment.Id = "env"

	rd, err := core.NewProcessor(registry).ProcessResource("pingone_identity_propagation_plan", plan)
	require.NoError(t, err)
	assert.Equal(t, "p1", rd.ID)
	assert.Equal(t, "Plan One", rd.Name)
	assert.Equal(t, "Plan One", rd.Attributes["name"])
}
