package admin_test

import (
	"context"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/synqronlabs/corbie-go/v2/admin"
	"github.com/synqronlabs/corbie-go/v2/admin/api"
)

const testListenerCredentialJSON = `{
	"id": "55555555-5555-5555-5555-555555555555",
	"tenant_id": "` + testTenantID + `",
	"listener_id": "` + testListenerID + `",
	"username": "crb_tx_55555555"
}`

func TestListenerCredentialsServiceListAndDelete(t *testing.T) {
	var calls atomic.Int32
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base := "/v1/tenants/acme/listeners/" + testListenerID + "/credentials"
		switch {
		case r.Method == http.MethodGet && r.URL.Path == base:
			calls.Add(1)
			if got, want := r.URL.Query().Get("page_size"), "2"; got != want {
				t.Errorf("page_size = %q, want %q", got, want)
			}
			switch r.URL.Query().Get("page_token") {
			case "":
				w.Header().Set("X-Next-Page-Token", "credentials-2")
				writeJSON(w, http.StatusOK, "["+testListenerCredentialJSON+"]")
			case "credentials-2":
				writeJSON(w, http.StatusOK, "["+testListenerCredentialJSON+"]")
			default:
				t.Errorf("unexpected page_token %q", r.URL.Query().Get("page_token"))
			}
		case r.Method == http.MethodDelete && r.URL.Path == base+"/55555555-5555-5555-5555-555555555555":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			writeProblem(w, http.StatusNotFound, testProblemJSON)
		}
	}))

	ctx := context.Background()
	ws := client.Workspace("acme")
	listenerID := uuid.MustParse(testListenerID)

	credentials, err := admin.Collect(ws.ListenerCredentials.List(ctx, listenerID, admin.ListListenerCredentialsOptions{
		ListOptions: admin.ListOptions{PageSize: 2},
	}))
	if err != nil {
		t.Fatalf("List() error: %v", err)
	}
	if got, want := len(credentials), 2; got != want {
		t.Errorf("credentials = %d, want %d", got, want)
	}
	if got, want := calls.Load(), int32(2); got != want {
		t.Errorf("list requests = %d, want %d", got, want)
	}
	if err := ws.ListenerCredentials.DeleteCredential(ctx, listenerID, uuid.MustParse("55555555-5555-5555-5555-555555555555")); err != nil {
		t.Fatalf("DeleteCredential() error: %v", err)
	}
}

func TestAuditLogListFilters(t *testing.T) {
	createdFrom := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/v1/tenants/acme/audit-log"; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		query := r.URL.Query()
		if got, want := query.Get("actor_kind"), "human"; got != want {
			t.Errorf("actor_kind = %q, want %q", got, want)
		}
		if got, want := query.Get("actor_id"), "user-1"; got != want {
			t.Errorf("actor_id = %q, want %q", got, want)
		}
		if got, want := query.Get("status"), "success"; got != want {
			t.Errorf("status = %q, want %q", got, want)
		}
		if got, want := query.Get("q"), "login"; got != want {
			t.Errorf("q = %q, want %q", got, want)
		}
		if query.Get("created_from") == "" {
			t.Error("created_from is empty, want a timestamp")
		}
		writeJSON(w, http.StatusOK, "[]")
	}))

	logs, err := admin.Collect(client.Workspace("acme").AuditLog.List(context.Background(), admin.ListAuditLogOptions{
		Search:      "login",
		ActorKind:   api.ListAuditLogActorKindHuman,
		ActorID:     "user-1",
		Status:      api.ListAuditLogStatusSuccess,
		CreatedFrom: &createdFrom,
	}))
	if err != nil {
		t.Fatalf("List() error: %v", err)
	}
	if len(logs) != 0 {
		t.Errorf("logs = %d, want 0", len(logs))
	}
}

func TestMailAnalyticsQuery(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/v1/tenants/acme/mail-analytics/overview"; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		query := r.URL.Query()
		if query.Get("start_at") == "" || query.Get("end_at") == "" {
			t.Errorf("missing analytics interval: %s", r.URL.RawQuery)
		}
		writeProblem(w, http.StatusNotFound, testProblemJSON)
	}))

	_, err := client.Workspace("acme").MailAnalytics.GetOverview(context.Background(), admin.GetMailAnalyticsOverviewQuery{
		StartAt: start,
		EndAt:   end,
	})
	if !admin.IsCode(err, "not_found") {
		t.Fatalf("GetOverview() error = %v, want not_found API error", err)
	}
}

func TestRecipientSetMembersList(t *testing.T) {
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/v1/tenants/acme/recipient-sets/set-1/members"; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		if got, want := r.URL.Query().Get("q"), "member"; got != want {
			t.Errorf("q = %q, want %q", got, want)
		}
		writeJSON(w, http.StatusOK, "[]")
	}))

	members, err := admin.Collect(client.Workspace("acme").RecipientSets.ListMembers(
		context.Background(),
		"set-1",
		admin.ListRecipientSetMembersOptions{Search: "member"},
	))
	if err != nil {
		t.Fatalf("ListMembers() error: %v", err)
	}
	if len(members) != 0 {
		t.Errorf("members = %d, want 0", len(members))
	}
}

func TestResourceSearchRequiresQuery(t *testing.T) {
	var calls atomic.Int32
	client := newTestClient(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		calls.Add(1)
	}))

	var gotErr error
	for _, err := range client.Workspace("acme").ResourceSearch.Search(context.Background(), admin.SearchTenantResourcesOptions{}) {
		gotErr = err
		break
	}
	if gotErr == nil {
		t.Fatal("Search() error = nil, want validation error")
	}
	if calls.Load() != 0 {
		t.Errorf("requests = %d, want 0", calls.Load())
	}
}

func TestAuditLogPages(t *testing.T) {
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Previous-Page-Token", "previous")
		w.Header().Set("X-Next-Page-Token", "next")
		w.Header().Set("X-Last-Page-Token", "last")
		writeJSON(w, http.StatusOK, "[]")
	}))

	pager := client.Workspace("acme").AuditLog.Pages(admin.ListAuditLogOptions{})
	if !pager.Next(context.Background()) {
		t.Fatalf("Next() = false, want true: %v", pager.Err())
	}
	page := pager.Page()
	if page.PreviousToken != "previous" || page.NextToken != "next" || page.LastToken != "last" {
		t.Errorf("Page() = %+v, want previous/next/last tokens", page)
	}
	if pager.PreviousToken() != "previous" || pager.LastToken() != "last" {
		t.Errorf("Pager tokens = %q/%q, want previous/last", pager.PreviousToken(), pager.LastToken())
	}
}

func TestAuditLogPagesValidation(t *testing.T) {
	var calls atomic.Int32
	client := newTestClient(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		calls.Add(1)
	}))

	pager := client.Workspace("acme").AuditLog.Pages(admin.ListAuditLogOptions{
		ListOptions: admin.ListOptions{PageSize: -1},
	})
	if pager.Next(context.Background()) {
		t.Fatal("Next() = true, want false")
	}
	if pager.Err() == nil {
		t.Fatal("Err() = nil, want validation error")
	}
	if calls.Load() != 0 {
		t.Errorf("requests = %d, want 0", calls.Load())
	}
}

func TestMembersList(t *testing.T) {
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/v1/tenants/acme/members"; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		writeJSON(w, http.StatusOK, "[]")
	}))

	members, err := admin.Collect(client.Workspace("acme").Members.List(
		context.Background(),
		admin.ListMembersOptions{},
	))
	if err != nil {
		t.Fatalf("List() error: %v", err)
	}
	if len(members) != 0 {
		t.Errorf("members = %d, want 0", len(members))
	}
}

func TestConnectedAppsListIncludesStatus(t *testing.T) {
	const (
		activeID  = "88888888-8888-8888-8888-888888888888"
		revokedID = "99999999-9999-9999-9999-999999999999"
	)
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/v1/tenants/acme/connected-apps"; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		writeJSON(w, http.StatusOK, `[
			{
				"id": "`+activeID+`",
				"app_name": "Calendar",
				"client_id": "client-calendar",
				"scopes": ["mail.read"],
				"status": "active",
				"approved_at": "2026-12-01T00:00:00Z"
			},
			{
				"id": "`+revokedID+`",
				"app_name": "Legacy",
				"client_id": "client-legacy",
				"scopes": [],
				"status": "revoked",
				"approved_at": "2026-11-01T00:00:00Z",
				"revoked_at": "2026-12-02T00:00:00Z"
			}
		]`)
	}))

	installations, err := client.Workspace("acme").ConnectedApps.List(context.Background())
	if err != nil {
		t.Fatalf("List() error: %v", err)
	}
	if got, want := len(installations), 2; got != want {
		t.Fatalf("installations = %d, want %d", got, want)
	}
	if got, want := installations[0].Status, admin.ConnectedAppInstallationStatusActive; got != want {
		t.Errorf("active status = %q, want %q", got, want)
	}
	if installations[0].RevokedAt.Set {
		t.Error("active installation has revoked_at set")
	}
	revoked := installations[1]
	if got, want := revoked.Status, admin.ConnectedAppInstallationStatusRevoked; got != want {
		t.Errorf("revoked status = %q, want %q", got, want)
	}
	if !revoked.RevokedAt.Set {
		t.Fatal("revoked installation has no revoked_at")
	}
	if got, want := revoked.RevokedAt.Value.Format(time.RFC3339), "2026-12-02T00:00:00Z"; got != want {
		t.Errorf("revoked_at = %q, want %q", got, want)
	}
}

func TestWebhookSubscriptionsService(t *testing.T) {
	const (
		subscriptionID = "77777777-7777-7777-7777-777777777777"
		endpointID     = "66666666-6666-6666-6666-666666666666"
	)
	base := "/v1/tenants/acme/listeners/" + testListenerID + "/webhook-subscriptions"
	subscription := `{
		"id": "` + subscriptionID + `",
		"tenant_id": "` + testTenantID + `",
		"listener_id": "` + testListenerID + `",
		"webhook_endpoint_id": "` + endpointID + `",
		"event_types": ["accepted", "attempt"],
		"created_at": "2026-12-16T00:00:00Z"
	}`
	var replaced atomic.Bool
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == base:
			writeJSON(w, http.StatusOK, "["+subscription+"]")
		case r.Method == http.MethodPost && r.URL.Path == base:
			var body api.CreateWebhookSubscriptionRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode create: %v", err)
			}
			if body.WebhookEndpointID.String() != endpointID {
				t.Errorf("webhook_endpoint_id = %s", body.WebhookEndpointID)
			}
			if len(body.EventTypes) != 1 || body.EventTypes[0] != api.WebhookEventTypesItem_ {
				t.Errorf("event_types = %v", body.EventTypes)
			}
			writeJSON(w, http.StatusCreated, subscription)
		case r.Method == http.MethodPut && r.URL.Path == base+"/"+subscriptionID:
			replaced.Store(true)
			var body api.ReplaceWebhookSubscriptionRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode replace: %v", err)
			}
			if len(body.EventTypes) != 1 || body.EventTypes[0] != api.WebhookEventTypesItem_fault {
				t.Errorf("event_types = %v", body.EventTypes)
			}
			writeJSON(w, http.StatusOK, subscription)
		case r.Method == http.MethodDelete && r.URL.Path == base+"/"+subscriptionID:
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			writeProblem(w, http.StatusNotFound, testProblemJSON)
		}
	}))

	ctx := context.Background()
	ws := client.Workspace("acme")
	listenerID := uuid.MustParse(testListenerID)
	subscriptions, err := admin.Collect(ws.WebhookSubscriptions.List(ctx, listenerID, admin.ListWebhookSubscriptionsOptions{}))
	if err != nil {
		t.Fatalf("List() error: %v", err)
	}
	if len(subscriptions) != 1 || subscriptions[0].ID.String() != subscriptionID {
		t.Errorf("subscriptions = %+v", subscriptions)
	}
	if _, err := ws.WebhookSubscriptions.Create(ctx, listenerID, admin.CreateWebhookSubscriptionRequest{
		WebhookEndpointID: uuid.MustParse(endpointID),
		EventTypes:        admin.WebhookEventTypes{api.WebhookEventTypesItem_},
	}); err != nil {
		t.Fatalf("Create() error: %v", err)
	}
	if _, err := ws.WebhookSubscriptions.Replace(ctx, listenerID, uuid.MustParse(subscriptionID), admin.ReplaceWebhookSubscriptionRequest{
		EventTypes: admin.WebhookEventTypes{api.WebhookEventTypesItem_fault},
	}); err != nil {
		t.Fatalf("Replace() error: %v", err)
	}
	if !replaced.Load() {
		t.Error("replace request not sent")
	}
	if err := ws.WebhookSubscriptions.Delete(ctx, listenerID, uuid.MustParse(subscriptionID)); err != nil {
		t.Fatalf("Delete() error: %v", err)
	}
}
