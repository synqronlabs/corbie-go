// Package mail submits email through the Corbie SMTP submission service and
// provides runtime helpers for the mail-facing Corbie integration surfaces.
//
// The package wraps the open-source github.com/synqronlabs/raven SMTP client
// and message builder behind a small, Corbie-specific API. A minimal
// submission looks like:
//
//	client, err := mail.New(
//		mail.WithAddress("smtp.corbie.mx", 587),
//		mail.WithCredentials(username, secret),
//	)
//	if err != nil {
//		return err
//	}
//	defer client.Close()
//
//	result, err := client.Send(ctx, mail.NewMessage().
//		From("Acme <noreply@acme.example>").
//		To("customer@example.com").
//		Subject("Your receipt").
//		Text("Thanks for your order."))
//	if err != nil {
//		return err
//	}
//	log.Printf("accepted as %s", result.MessageRef)
//
// Authentication uses a Corbie submission API key. The username is the key's
// username, for example "crb_tx_ab12cd34ef56", and the secret is the key's
// secret. The submission service requires STARTTLS and SMTP AUTH; both are
// enabled by default.
//
// The client does not retry a submission. Corbie de-duplicates submissions
// best effort against the message's Message-ID, scoped by tenant, listener, and
// recipient. To make a retry collapse instead of delivering twice, set a stable
// [Message.MessageID] before the first attempt and reuse it on every retry.
// When no Message-ID is set, a fresh one is generated for each [Client.Send],
// and a retry is treated as a new message.
//
// Subpackages cover the remaining runtime surfaces:
//
//   - github.com/synqronlabs/corbie-go/mail/webhook verifies signed corbie.http
//     endpoint calls made by routing scripts.
//   - github.com/synqronlabs/corbie-go/mail/feedback submits recipient
//     feedback to the Corbie feedback service.
//   - github.com/synqronlabs/corbie-go/mail/notify consumes client
//     notification events over NATS and downloads raw messages referenced by
//     accepted events.
//   - github.com/synqronlabs/corbie-go/mail/mime parses inbound RFC 5322
//     messages into headers, addresses, bodies, and attachments.
//
// Control-plane administration, including suppression lists, deliverability
// reporting, and mail analytics, lives in
// github.com/synqronlabs/corbie-go/admin.
package mail
