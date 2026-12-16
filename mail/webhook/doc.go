// Package webhook verifies signed Corbie endpoint calls.
//
// Routing scripts call tenant-registered endpoints with corbie.http, and a
// listener webhook subscription POSTs client notification events to an
// endpoint. Corbie signs each call with the endpoint's HMAC-SHA256 key. The
// signature covers the request method, public URL, raw body, timestamp, and
// request ID, and is sent in the X-Corbie-* headers. A receiver verifies the
// request with a [Verifier] and then parses the payload its endpoint defines:
//
//	verifier, err := webhook.NewVerifier(webhook.WithSecret(signingSecret))
//	if err != nil {
//		return err
//	}
//
//	func handle(w http.ResponseWriter, r *http.Request) {
//		if err := verifier.Verify(r); err != nil {
//			status := http.StatusBadRequest
//			switch {
//			case errors.Is(err, webhook.ErrInvalidSignature):
//				status = http.StatusUnauthorized
//			case errors.Is(err, webhook.ErrBodyTooLarge):
//				status = http.StatusRequestEntityTooLarge
//			}
//			http.Error(w, "invalid request", status)
//			return
//		}
//		// The script decides the body; decode your own schema here.
//	}
//
// Verify reads and restores the request body, so the handler can decode it
// afterwards. It returns [ErrBodyTooLarge] for a body over the configured
// limit.
//
// The signing secret is shown only once, when the endpoint is created or its
// secret is rotated. Store it and pass it to [WithSecret]. The secret is used
// as literal key bytes; do not base64-decode it.
//
// The X-Corbie-Listener and X-Corbie-Revision headers identify the script call
// but are not part of the signed canonical request. Treat them as context, not
// as an authorization decision.
//
// A webhook subscription delivery carries the event type in [HeaderEvent] and
// the same notification JSON a worker reads from
// [github.com/synqronlabs/corbie-go/v2/mail/notify]. Use [Verifier.VerifyEvent] to
// verify the signature and decode the event:
//
//	event, err := verifier.VerifyEvent(r)
//
// An endpoint configured with a stored credential is called with that
// credential header instead of Corbie's signature. Such calls carry no
// X-Corbie-* headers, so this package does not verify them; authenticate the
// credential the endpoint expects.
package webhook
