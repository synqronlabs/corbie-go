package admin_test

import (
	"context"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"github.com/synqronlabs/corbie-go/v2/admin"
	"github.com/synqronlabs/corbie-go/v2/admin/api"
)

const testScriptRevisionJSON = `{
	"id": "66666666-6666-6666-6666-666666666666",
	"listener_id": "` + testListenerID + `",
	"revision": 3,
	"status": "draft",
	"publishable": true,
	"source": "function handle(mail, corbie) return corbie.drop{} end",
	"source_sha256": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	"schema_version": "corbie/mail/v1",
	"dependencies": {
		"forward": [],
		"relay": [],
		"storage": [],
		"endpoint": [],
		"template": [],
		"pool": [],
		"sets": []
	},
	"diagnostics": [],
	"created_by": "user-1",
	"created_at": "2026-01-01T00:00:00Z"
}`

const testListenerScriptJSON = `{
	"listener_id": "` + testListenerID + `",
	"listener_type": "mta",
	"body_access": false
}`

const testScriptSimulationJSON = `{
	"revision": 3,
	"terminal": {"kind": "drop"},
	"default_applied": false,
	"intents": [],
	"skipped": [],
	"log": [],
	"http_calls": [{
		"endpoint": "https://example.test/check",
		"status": 200,
		"duration_ms": 12,
		"timeout_ms": 800,
		"request_bytes": 10,
		"response_bytes": 20
	}],
	"trace": [],
	"duration_us": 42
}`

func TestRoutingScriptsLifecycle(t *testing.T) {
	var created, fetched, listed, simulated, published, rolledBack, exported, bodyAccess, deleted atomic.Bool

	base := "/v1/tenants/acme/listeners/" + testListenerID + "/script"
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == base:
			fetched.Store(true)
			writeJSON(w, http.StatusOK, testListenerScriptJSON)
		case r.Method == http.MethodDelete && r.URL.Path == base:
			deleted.Store(true)
			writeJSON(w, http.StatusOK, testListenerScriptJSON)
		case r.Method == http.MethodPost && r.URL.Path == base+"/revisions":
			created.Store(true)
			var body api.CreateScriptRevisionRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode request: %v", err)
			}
			if got, want := body.Source, "function handle(mail, corbie) return corbie.drop{} end"; got != want {
				t.Errorf("source = %q, want %q", got, want)
			}
			writeJSON(w, http.StatusCreated, testScriptRevisionJSON)
		case r.Method == http.MethodGet && r.URL.Path == base+"/revisions/3":
			writeJSON(w, http.StatusOK, testScriptRevisionJSON)
		case r.Method == http.MethodGet && r.URL.Path == base+"/revisions":
			listed.Store(true)
			if got, want := r.URL.Query().Get("page_size"), "5"; got != want {
				t.Errorf("page_size = %q, want %q", got, want)
			}
			if r.URL.Query().Get("page_token") == "" {
				w.Header().Set("X-Next-Page-Token", "next")
			}
			writeJSON(w, http.StatusOK, "[]")
		case r.Method == http.MethodPost && r.URL.Path == base+"/revisions/3/simulate":
			simulated.Store(true)
			var body api.SimulateScriptRevisionRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode request: %v", err)
			}
			if !body.Fixture.Set {
				t.Error("fixture is not set")
			}
			writeJSON(w, http.StatusOK, testScriptSimulationJSON)
		case r.Method == http.MethodPost && r.URL.Path == base+"/revisions/3/publish":
			published.Store(true)
			writeJSON(w, http.StatusOK, testListenerScriptJSON)
		case r.Method == http.MethodPost && r.URL.Path == base+"/rollback":
			rolledBack.Store(true)
			var body api.RollbackListenerScriptRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode request: %v", err)
			}
			if got, want := body.Revision, int32(2); got != want {
				t.Errorf("revision = %d, want %d", got, want)
			}
			writeJSON(w, http.StatusOK, testListenerScriptJSON)
		case r.Method == http.MethodPost && r.URL.Path == base+"/export":
			exported.Store(true)
			writeJSON(w, http.StatusOK, `{
				"listener_id": "`+testListenerID+`",
				"revision": 3,
				"source": "function handle(mail, corbie) return corbie.drop{} end",
				"dependencies": {"forward":[],"relay":[],"storage":[],"endpoint":[],"template":[],"pool":[],"sets":[]}
			}`)
		case r.Method == http.MethodPut && r.URL.Path == base+"/body-access":
			bodyAccess.Store(true)
			var body api.UpdateListenerScriptBodyAccessRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode request: %v", err)
			}
			if !body.Enabled {
				t.Error("enabled = false, want true")
			}
			writeJSON(w, http.StatusOK, testListenerScriptJSON)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			writeProblem(w, http.StatusNotFound, testProblemJSON)
		}
	}))

	ctx := context.Background()
	ws := client.Workspace("acme")
	listenerID := uuid.MustParse(testListenerID)

	if _, err := ws.RoutingScripts.Get(ctx, listenerID); err != nil {
		t.Fatalf("Get() error: %v", err)
	}
	if _, err := ws.RoutingScripts.Delete(ctx, listenerID); err != nil {
		t.Fatalf("Delete() error: %v", err)
	}
	revision, err := ws.RoutingScripts.CreateRevision(ctx, listenerID, "function handle(mail, corbie) return corbie.drop{} end")
	if err != nil {
		t.Fatalf("CreateRevision() error: %v", err)
	}
	if got, want := revision.Revision, int32(3); got != want {
		t.Errorf("revision = %d, want %d", got, want)
	}
	if _, err := ws.RoutingScripts.GetRevision(ctx, listenerID, 3); err != nil {
		t.Fatalf("GetRevision() error: %v", err)
	}
	revisions, err := admin.Collect(ws.RoutingScripts.ListRevisions(ctx, listenerID, admin.ListScriptRevisionsOptions{
		ListOptions: admin.ListOptions{PageSize: 5},
	}))
	if err != nil {
		t.Fatalf("ListRevisions() error: %v", err)
	}
	if len(revisions) != 0 {
		t.Errorf("revisions = %d, want 0", len(revisions))
	}
	simulation, err := ws.RoutingScripts.SimulateRevision(ctx, listenerID, 3, api.SimulateScriptRevisionRequest{
		Fixture: api.NewOptSimulationFixture(api.SimulationFixture{}),
	})
	if err != nil {
		t.Fatalf("SimulateRevision() error: %v", err)
	}
	if got, want := len(simulation.HTTPCalls), 1; got != want {
		t.Fatalf("HTTPCalls = %d, want %d", got, want)
	}
	if got, want := simulation.HTTPCalls[0].TimeoutMs, int64(800); got != want {
		t.Errorf("HTTPCalls[0].TimeoutMs = %d, want %d", got, want)
	}
	if _, err := ws.RoutingScripts.PublishRevision(ctx, listenerID, 3); err != nil {
		t.Fatalf("PublishRevision() error: %v", err)
	}
	if _, err := ws.RoutingScripts.Rollback(ctx, listenerID, 2); err != nil {
		t.Fatalf("Rollback() error: %v", err)
	}
	if _, err := ws.RoutingScripts.Export(ctx, listenerID); err != nil {
		t.Fatalf("Export() error: %v", err)
	}
	if _, err := ws.RoutingScripts.SetBodyAccess(ctx, listenerID, true); err != nil {
		t.Fatalf("SetBodyAccess() error: %v", err)
	}

	if !created.Load() || !fetched.Load() || !listed.Load() || !simulated.Load() ||
		!published.Load() || !rolledBack.Load() || !exported.Load() || !bodyAccess.Load() || !deleted.Load() {
		t.Errorf("requests created=%v fetched=%v listed=%v simulated=%v published=%v rolledBack=%v exported=%v bodyAccess=%v deleted=%v",
			created.Load(), fetched.Load(), listed.Load(), simulated.Load(), published.Load(),
			rolledBack.Load(), exported.Load(), bodyAccess.Load(), deleted.Load())
	}
}

func TestRoutingScriptsRevisionPages(t *testing.T) {
	base := "/v1/tenants/acme/listeners/" + testListenerID + "/script/revisions"
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, base; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		if got := r.URL.Query().Get("page_token"); got != "" {
			t.Errorf("page_token = %q, want empty for the first page", got)
		}
		w.Header().Set("X-Next-Page-Token", "next")
		writeJSON(w, http.StatusOK, `[{
			"id": "66666666-6666-6666-6666-666666666666",
			"listener_id": "`+testListenerID+`",
			"revision": 3,
			"status": "draft",
			"publishable": true,
			"source_sha256": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			"schema_version": "corbie/mail/v1",
			"created_by": "user-1",
			"created_at": "2026-01-01T00:00:00Z"
		}]`)
	}))

	pager := client.Workspace("acme").RoutingScripts.RevisionPages(uuid.MustParse(testListenerID), admin.ListScriptRevisionsOptions{})
	if !pager.Next(context.Background()) {
		t.Fatalf("Next() = false, want true: %v", pager.Err())
	}
	if got, want := len(pager.Items()), 1; got != want {
		t.Errorf("items = %d, want %d", got, want)
	}
	page := pager.Page()
	if page.NextToken != "next" {
		t.Errorf("Page().NextToken = %q, want %q", page.NextToken, "next")
	}
}
