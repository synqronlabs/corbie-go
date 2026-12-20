package admin

import (
	"context"
	"iter"

	"github.com/google/uuid"

	"github.com/synqronlabs/corbie-go/v2/admin/api"
)

// ListScriptRevisionsOptions filters and paginates revisions of a listener's
// routing script.
//
// The zero value lists revisions newest first with the server's default page
// size.
type ListScriptRevisionsOptions struct {
	ListOptions
}

// apply validates the options and copies them into params.
func (o ListScriptRevisionsOptions) apply(params *api.ListListenerScriptRevisionsParams) error {
	return o.ListOptions.apply(&params.PageSize)
}

// RoutingScriptsService manages the Lua routing scripts of one tenant's
// listeners.
//
// Each listener has at most one published script revision. A listener without
// a published script uses its listener-type default: submission listeners
// deliver through the shared pool, and MTA listeners drop after acceptance.
// Obtain a service from [Workspace]. It is safe for concurrent use.
type RoutingScriptsService struct {
	client *Client
	slug   string
}

// Get returns a listener's routing script: its published revision, when one
// exists, and its body-access setting.
func (s *RoutingScriptsService) Get(ctx context.Context, listenerID uuid.UUID) (*api.ListenerScript, error) {
	res, err := s.client.GetListenerScript(ctx, api.GetListenerScriptParams{
		Slug:       api.TenantSlug(s.slug),
		ListenerID: listenerID,
	})
	return resultPtr[api.ListenerScript](res, err)
}

// Delete unpublishes the listener's routing script so it runs the
// listener-type default again: submission listeners deliver through the shared
// pool, and MTA listeners drop every message they accept.
//
// The published revision becomes superseded and the revision history is kept,
// so Rollback can restore it. Delete is idempotent: a listener with no
// published script is returned unchanged.
func (s *RoutingScriptsService) Delete(ctx context.Context, listenerID uuid.UUID) (*api.ListenerScript, error) {
	res, err := s.client.DeleteListenerScript(ctx, api.DeleteListenerScriptParams{
		Slug:       api.TenantSlug(s.slug),
		ListenerID: listenerID,
	})
	return resultPtr[api.ListenerScript](res, err)
}

// CreateRevision saves a new draft revision and validates it immediately.
//
// A draft is created even when it does not compile, so work is never lost.
// Inspect ScriptRevision.Publishable and ScriptRevision.Diagnostics to learn
// whether it can be published and what to fix.
func (s *RoutingScriptsService) CreateRevision(ctx context.Context, listenerID uuid.UUID, source string) (*api.ScriptRevision, error) {
	res, err := s.client.CreateListenerScriptRevision(ctx, &api.CreateScriptRevisionRequest{Source: source}, api.CreateListenerScriptRevisionParams{
		Slug:       api.TenantSlug(s.slug),
		ListenerID: listenerID,
	})
	return resultPtr[api.ScriptRevision](res, err)
}

// GetRevision returns one revision's source, dependencies, and save-time
// diagnostics.
func (s *RoutingScriptsService) GetRevision(ctx context.Context, listenerID uuid.UUID, revision int32) (*api.ScriptRevision, error) {
	res, err := s.client.GetListenerScriptRevision(ctx, api.GetListenerScriptRevisionParams{
		Slug:       api.TenantSlug(s.slug),
		ListenerID: listenerID,
		Revision:   revision,
	})
	return resultPtr[api.ScriptRevision](res, err)
}

// ListRevisions returns a lazy sequence of a listener's script revisions,
// newest first.
//
// Pages are fetched only as the sequence is consumed. A validation, transport,
// or API error is yielded once and stops iteration.
func (s *RoutingScriptsService) ListRevisions(ctx context.Context, listenerID uuid.UUID, opts ListScriptRevisionsOptions) iter.Seq2[api.ScriptRevisionSummary, error] {
	params := api.ListListenerScriptRevisionsParams{
		Slug:       api.TenantSlug(s.slug),
		ListenerID: listenerID,
	}
	if err := opts.apply(&params); err != nil {
		return errorSeq[api.ScriptRevisionSummary](err)
	}
	return paginate(ctx, opts.PageToken, func(ctx context.Context, token string) ([]api.ScriptRevisionSummary, string, error) {
		page, err := s.fetchRevisionPage(ctx, params, token)
		if err != nil {
			return nil, "", err
		}
		return page.Items, page.NextToken, nil
	})
}

// RevisionPages returns a page-level iterator over a listener's script
// revisions.
//
// The first page is fetched when Next is called. Use [Pager.Page] for the
// cursor metadata of the most recently loaded page.
func (s *RoutingScriptsService) RevisionPages(listenerID uuid.UUID, opts ListScriptRevisionsOptions) *Pager[api.ScriptRevisionSummary] {
	params := api.ListListenerScriptRevisionsParams{
		Slug:       api.TenantSlug(s.slug),
		ListenerID: listenerID,
	}
	if err := opts.apply(&params); err != nil {
		return errorPager[api.ScriptRevisionSummary](err)
	}
	return newPager(func(ctx context.Context, token string) (Page[api.ScriptRevisionSummary], error) {
		return s.fetchRevisionPage(ctx, params, token)
	})
}

func (s *RoutingScriptsService) fetchRevisionPage(ctx context.Context, params api.ListListenerScriptRevisionsParams, token string) (Page[api.ScriptRevisionSummary], error) {
	pageParams := params
	if token != "" {
		pageParams.PageToken = api.NewOptString(token)
	}
	res, err := s.client.ListListenerScriptRevisions(ctx, pageParams)
	if err != nil {
		return Page[api.ScriptRevisionSummary]{}, err
	}
	page, ok := res.(pageResponse[api.ScriptRevisionSummary])
	if !ok {
		return Page[api.ScriptRevisionSummary]{}, problemError(res)
	}
	next, _ := NextPageToken(res)
	previous, _ := PreviousPageToken(res)
	last, _ := LastPageToken(res)
	return Page[api.ScriptRevisionSummary]{
		Items:         page.GetResponse(),
		NextToken:     next,
		PreviousToken: previous,
		LastToken:     last,
	}, nil
}

// SimulateRevision runs a revision against a synthesized fixture.
//
// corbie.http calls answer from the supplied stubs instead of making real
// requests, and recipient sets come from the request. Nothing is delivered or
// stored. Use it to check a draft before publishing it.
func (s *RoutingScriptsService) SimulateRevision(ctx context.Context, listenerID uuid.UUID, revision int32, request api.SimulateScriptRevisionRequest) (*api.ScriptSimulationResult, error) {
	res, err := s.client.SimulateListenerScriptRevision(ctx, &request, api.SimulateListenerScriptRevisionParams{
		Slug:       api.TenantSlug(s.slug),
		ListenerID: listenerID,
		Revision:   revision,
	})
	return resultPtr[api.ScriptSimulationResult](res, err)
}

// PublishRevision makes a publishable draft the listener's live script.
//
// Dependencies are re-resolved before the active pointer moves, and runtimes
// pick up the change within 30 seconds.
func (s *RoutingScriptsService) PublishRevision(ctx context.Context, listenerID uuid.UUID, revision int32) (*api.ListenerScript, error) {
	res, err := s.client.PublishListenerScriptRevision(ctx, api.PublishListenerScriptRevisionParams{
		Slug:       api.TenantSlug(s.slug),
		ListenerID: listenerID,
		Revision:   revision,
	})
	return resultPtr[api.ListenerScript](res, err)
}

// Rollback points the listener at a previously published revision.
//
// The revision must already have been published and later superseded. Its
// dependencies are re-resolved before it becomes live again.
func (s *RoutingScriptsService) Rollback(ctx context.Context, listenerID uuid.UUID, revision int32) (*api.ListenerScript, error) {
	res, err := s.client.RollbackListenerScript(ctx, &api.RollbackListenerScriptRequest{Revision: revision}, api.RollbackListenerScriptParams{
		Slug:       api.TenantSlug(s.slug),
		ListenerID: listenerID,
	})
	return resultPtr[api.ListenerScript](res, err)
}

// Export returns the currently published revision's source and manifest.
func (s *RoutingScriptsService) Export(ctx context.Context, listenerID uuid.UUID) (*api.ExportedListenerScript, error) {
	res, err := s.client.ExportListenerScript(ctx, api.ExportListenerScriptParams{
		Slug:       api.TenantSlug(s.slug),
		ListenerID: listenerID,
	})
	return resultPtr[api.ExportedListenerScript](res, err)
}

// SetBodyAccess opts an MTA listener's script in or out of the mail.body
// methods, which read the spooled message within per-method caps.
//
// Submission listeners cannot enable body access, a script that uses
// mail.body cannot be published or simulated while body access is off, and
// body access cannot be turned off while the live script uses mail.body.
func (s *RoutingScriptsService) SetBodyAccess(ctx context.Context, listenerID uuid.UUID, enabled bool) (*api.ListenerScript, error) {
	res, err := s.client.UpdateListenerScriptBodyAccess(ctx, &api.UpdateListenerScriptBodyAccessRequest{Enabled: enabled}, api.UpdateListenerScriptBodyAccessParams{
		Slug:       api.TenantSlug(s.slug),
		ListenerID: listenerID,
	})
	return resultPtr[api.ListenerScript](res, err)
}
