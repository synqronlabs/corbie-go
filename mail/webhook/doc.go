// Package webhook verifies signed mxRaven endpoint calls.
//
// Routing scripts call tenant-registered endpoints with mx.http, and mxRaven
// signs each call with the endpoint's HMAC-SHA256 key. The signature covers the
// request method, public URL, raw body, timestamp, and request ID, and is sent
// in the X-MxRaven-* headers. A receiver verifies the request with a [Verifier]
// and then parses the payload its endpoint defines:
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
// The X-MxRaven-Listener and X-MxRaven-Revision headers identify the script
// call but are not part of the signed canonical request. Treat them as
// context, not as an authorization decision.
//
// An endpoint configured with a stored credential is called with that
// credential header instead of mxRaven's signature. Such calls carry no
// X-MxRaven-* headers, so this package does not verify them; authenticate the
// credential the endpoint expects.
//
// Webhook deliveries no longer exist: accepted messages, delivery attempts, and
// sampled routing-script faults arrive on the client notification stream in
// package [github.com/synqronlabs/mxraven-go/mail/notify].
package webhook
