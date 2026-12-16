// Package mime parses inbound RFC 5322 / MIME messages into headers, addresses,
// text and HTML bodies, and decoded attachments.
//
// An accepted notification describes inbound mail as JSON, and the full
// message remains available as raw RFC 5322 bytes behind the notification's
// RawEmail reference. [ParseEmail] turns those bytes into a structured
// [Email]; [FetchAndParseRawEmail] downloads the referenced message with
// [github.com/synqronlabs/corbie-go/v2/mail/notify.RawEmail.Fetch] and parses it
// in one step:
//
//	client.Consume(ctx, func(ctx context.Context, event notify.Event) error {
//		if event.Accepted == nil || event.Accepted.RawEmail.AccessToken == "" {
//			return nil
//		}
//		email, err := mime.FetchAndParseRawEmail(ctx, event.Accepted.RawEmail, nil)
//		if err != nil {
//			return err
//		}
//		log.Printf("%s: %d attachments", email.Subject, len(email.Attachments))
//		return nil
//	})
//
// The parser is defensive: malformed messages yield the best available
// interpretation rather than an error. It understands multipart/mixed,
// multipart/alternative, and multipart/related, decodes base64 and
// quoted-printable transfer encodings, decodes RFC 2047 encoded words, and
// reassembles RFC 2231 parameters. message/rfc822 parts are surfaced as
// attachments rather than parsed recursively. Only input that is structurally
// unbounded — excessive nesting or an excessive number of parts — is rejected,
// with [ErrTooDeep] or [ErrTooManyParts].
package mime
