package admin_test

import (
	"context"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"github.com/synqronlabs/corbie-go/v2/admin/api"
)

const testWebhookEndpointJSON = `{
	"id": "77777777-7777-7777-7777-777777777777",
	"tenant_id": "` + testTenantID + `",
	"webhook_ref": "risk",
	"display_name": "Risk service",
	"target_url": "https://risk.example.com/check",
	"signing_kid": "whk_test",
	"has_signing_secret": true,
	"credential_header": "X-API-Key",
	"is_active": true,
	"created_at": "2026-01-01T00:00:00Z",
	"updated_at": "2026-01-01T00:00:00Z"
}`

func TestWebhookEndpointCredentials(t *testing.T) {
	var set, removed atomic.Bool
	endpointID := uuid.MustParse("77777777-7777-7777-7777-777777777777")
	path := "/v1/tenants/acme/webhook-endpoints/" + endpointID.String() + "/credential"

	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, path; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		switch r.Method {
		case http.MethodPut:
			var body api.SetWebhookEndpointCredentialRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode request: %v", err)
			}
			if got, want := body.Header.Value, "X-API-Key"; !body.Header.Set || got != want {
				t.Errorf("header = %+v, want %q", body.Header, want)
			}
			if got, want := body.Value, "sk-123"; got != want {
				t.Errorf("value = %q, want %q", got, want)
			}
			set.Store(true)
			writeJSON(w, http.StatusOK, testWebhookEndpointJSON)
		case http.MethodDelete:
			removed.Store(true)
			writeJSON(w, http.StatusOK, testWebhookEndpointJSON)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			writeProblem(w, http.StatusNotFound, testProblemJSON)
		}
	}))

	ctx := context.Background()
	ws := client.Workspace("acme")

	endpoint, err := ws.WebhookEndpoints.SetCredential(ctx, endpointID, api.SetWebhookEndpointCredentialRequest{
		Header: api.NewOptString("X-API-Key"),
		Value:  "sk-123",
	})
	if err != nil {
		t.Fatalf("SetCredential() error: %v", err)
	}
	if got, want := endpoint.CredentialHeader.Value, "X-API-Key"; !endpoint.CredentialHeader.Set || got != want {
		t.Errorf("credential header = %+v, want %q", endpoint.CredentialHeader, want)
	}
	if _, err := ws.WebhookEndpoints.DeleteCredential(ctx, endpointID); err != nil {
		t.Fatalf("DeleteCredential() error: %v", err)
	}
	if !set.Load() || !removed.Load() {
		t.Errorf("requests set=%v removed=%v, want both true", set.Load(), removed.Load())
	}
}
