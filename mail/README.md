# Corbie Mail SDK

A Go SDK for the Corbie mail-facing runtime surfaces: SMTP and HTTPS
submission, signed routing-script endpoint and notification webhook
verification, inbound message parsing, recipient feedback, and client
notification consumption.

The library wraps the open-source
[`github.com/synqronlabs/raven`](https://github.com/synqronlabs/raven) SMTP
client and message builder behind a small, Corbie-specific API. Control-plane
administration such as suppression lists, deliverability reporting, and mail
analytics lives in the separate [`admin`](../admin) SDK.

## Install

```sh
go get github.com/synqronlabs/corbie-go/v2/mail
```

Requires Go 1.27.0 or later (see `go.mod`).

## Quick start

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/synqronlabs/corbie-go/v2/mail"
)

func main() {
	client, err := mail.New(
		mail.WithAddress("smtp.corbie.mx", mail.DefaultAddressPort),
		mail.WithCredentials("crb_tx_ab12cd34ef56", "your-credential-secret"),
	)
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	result, err := client.Send(context.Background(), mail.NewMessage().
		From("Acme <noreply@acme.example>").
		To("customer@example.com").
		Subject("Your receipt").
		Text("Thanks for your order.").
		HTML("<p>Thanks for your order.</p>"))
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println("accepted as", result.MessageRef)
}
```

## Authentication

Submission authenticates with a Corbie submission credential:

- **Username** is the credential's username, for example `crb_tx_ab12cd34ef56`.
  The stream code (`tx`, `mk`, `sys`) is part of the username.
- **Secret** is the credential's secret, returned only when it is created.

Create credentials with the `admin` SDK or the control-plane API. The server requires
STARTTLS and SMTP AUTH before `MAIL FROM`; both are enabled by default and
cannot be disabled.

The `MAIL FROM` address and the visible `From` header must use a verified,
sending-enabled domain that is granted to the submission listener, otherwise
the server rejects the transaction with a permanent SMTP error.

## Composing messages

`Message` is a mutable, chainable builder. A message can be sent more than once;
it is serialized on each `Send`.

```go
msg := mail.NewMessage().
	From("Acme <noreply@acme.example>").
	ReplyTo("support@acme.example").
	To("customer@example.com").
	Cc("accounting@acme.example").
	Bcc("audit@acme.example").
	Subject("Invoice 1842").
	Header("X-Campaign", "september").
	Text("Your invoice is attached.").
	HTML("<p>Your invoice is attached.</p>").
	AttachFile("invoice.pdf", pdfBytes)
```

- Setting both `Text` and `HTML` produces a `multipart/alternative` body.
- A body containing a line longer than 998 bytes is automatically encoded as
  `quoted-printable`, so the submission server's RFC 5322 line-length check
  cannot reject it; decoding restores the original body bytes.
- `AttachFile` adds a file with an `application/octet-stream` content type;
  use `Attach` to set a content type, or `AttachInline` for `cid:` references.
- `Bcc` adds envelope recipients without a visible `Bcc` header.
- `NullSender` uses a null reverse-path for bounce and auto-generated mail while
  keeping the `From` header.

## Sending raw messages

Use `SendRaw` to stream an already serialized RFC 5322 message with an explicit
envelope. This avoids parsing and is the efficient path for large or
pre-rendered messages. The caller is responsible for RFC 5322 correctness.

```go
result, err := client.SendRaw(ctx,
	mail.Envelope{
		From: "bounce@acme.example",
		To:   []string{"customer@example.com"},
	},
	renderedReader,
)
```

## Submitting over HTTPS

For environments that can make HTTP requests but cannot speak SMTP, use
`NewHTTP` (or `New` with `WithBaseURL`) to submit raw RFC 822 messages to
`POST /v1/messages`. The request uses HTTP Basic auth with the same listener
credential, sends `Content-Type: message/rfc822`, and puts the envelope in the
query string (`from`, repeated `to`). A `202` response means Corbie durably
queued the message.

```go
client, err := mail.NewHTTP(
	mail.WithBaseURL("https://smtp.corbie.mx"),
	mail.WithCredentials(username, secret),
)
if err != nil {
	log.Fatal(err)
}
defer client.Close()

result, err := client.Send(ctx, msg)
// or stream a pre-rendered message:
// result, err := client.SendRaw(ctx, mail.Envelope{From: from, To: recipients}, reader)
```

HTTPS submission supports a subset of SMTP: it is raw-message only, returns no
per-recipient detail, and rejects `DELIVERBY` and `REQUIRETLS` envelope
extensions. A refusal is a `*mail.HTTPError` with `StatusCode`, the stable
problem `Code`, `Detail`, and `RetryAfter`. When the mail server made the
decision, `SMTP` carries the underlying `*mail.SMTPError` and `errors.As` can
extract it too. Check `Retryable`/`Permanent` or the problem code to decide
whether to retry; the SDK does not retry automatically. Retry a `429` or `503`
with the same request and a stable `Message-ID`.

## Delivery deadlines

`DeliveryBy` requests delivery within a bounded window using the SMTP
`DELIVERBY` extension (RFC 2852). The window is relative to the time the server
accepts the message and is truncated to whole seconds.

```go
msg := mail.NewMessage().
	From("Acme <noreply@acme.example>").
	To("customer@example.com").
	Subject("Time-sensitive").
	Text("Please deliver promptly.").
	DeliveryBy(mail.DeliveryBy{
		Within: 2 * time.Hour,
		Mode:   mail.DeliveryReturn,
	})
```

`DeliveryNotify` (the default) asks the server to report a delay when the
deadline passes; `DeliveryReturn` asks it to return the message instead, and
requires a deadline of at least one second. Set `Trace` to request that the
delivery-by time be recorded in trace information. `DeliveryBy` is also
available on `Envelope` for `SendRaw`.

The submission server must advertise `DELIVERBY`, otherwise the send fails with
`mail.ErrDeliveryByUnsupported`.

## Requiring TLS

`RequireTLS` marks a message as requiring TLS on every delivery hop using the
`REQUIRETLS` extension (RFC 8689). A compliant receiving server refuses to
deliver the message over a non-TLS connection, which lets a sender report
delivery problems without transmitting message content in the clear.

```go
msg := mail.NewMessage().
	From("Acme <noreply@acme.example>").
	To("customer@example.com").
	Subject("Confidential").
	Text("Please protect this message in transit.").
	RequireTLS()
```

`RequireTLS` is also available on `Envelope` for `SendRaw`. The submission
server must advertise `REQUIRETLS` and the session must use STARTTLS (which the
client always requires), otherwise the send is rejected.

## Results

`Send` returns a `*Result`:

| Field | Description |
| --- | --- |
| `MessageRef` | Corbie message reference parsed from the `250 2.0.0 accepted; message_ref=<uuid>` reply. |
| `Code`, `Message` | The final SMTP reply. `Message` is for humans and is not stable. |
| `Recipients` | Per-recipient acceptance, when the server returned individual `RCPT` responses. |

`MessageRef` is the durable reference to use for correlation and analytics.

## Retrying and de-duplication

Corbie de-duplicates submissions **best effort** within its JetStream duplicate
window, keyed on the message's `Message-ID` and scoped by tenant, listener, and
recipient. It is not an exactly-once guarantee, and the SDK does not retry
automatically.

Set a stable `Message-ID` before the first attempt and reuse it on every retry.
Without an explicit Message-ID, the builder generates a fresh one for each
`Send`, so a retry is treated as a new message:

```go
msg := mail.NewMessage().
	From("Acme <noreply@acme.example>").
	To("customer@example.com").
	Subject("Your receipt").
	Text("Thanks for your order.").
	MessageID(orderID + "@acme.example") // stable across retries

for attempt := 1; attempt <= 3; attempt++ {
	result, err = client.Send(ctx, msg)
	if err == nil {
		break
	}
	var smtpErr *mail.SMTPError
	if errors.As(err, &smtpErr) && smtpErr.Permanent() {
		return err // retrying the same message will not help
	}
	time.Sleep(backoff(attempt))
}
```

Retries with the same Message-ID also return the same `Result.MessageRef`. For
`SendRaw`, put the stable Message-ID in the raw RFC 5322 bytes yourself; the SDK
does not rewrite a raw message.

## Errors

Rejected SMTP commands are returned as `*mail.SMTPError`:

```go
var smtpErr *mail.SMTPError
if errors.As(err, &smtpErr) {
	switch {
	case smtpErr.Permanent():
		// 5xx: do not retry the same message.
	case smtpErr.Transient():
		// 4xx: retry later.
	}
}
```

When the server replied but rejected the transaction, `Send` still returns a
`*Result` alongside the error so per-recipient detail is available.

HTTPS submission refusals are returned as `*mail.HTTPError`; inspect
`StatusCode`, `Code`, `RetryAfter`, and `Retryable`. When the response carries
an SMTP reply, `errors.As` also matches `*mail.SMTPError`.

Transport failures, connection errors, and context cancellation are returned
unchanged as wrapped errors.

## Connection pooling

`Client` keeps a bounded pool of authenticated connections and is safe for
concurrent use. The pool size defaults to 5 and is set with `WithPoolSize`.
A connection whose command fails is discarded rather than reused, because a
failed command can leave unread replies on the wire.

Always call `Close` to release pooled connections.

## Options

| Option | Description |
| --- | --- |
| `WithAddress(host string, port int)` | Submission server host and port for SMTP, or host and optional port for `NewHTTP` (default 443). |
| `WithBaseURL(string)` | HTTPS submission base URL. Selects HTTPS with `New`; use with `NewHTTP`. |
| `WithCredentials(username, secret string)` | Required. Submission credential. |
| `WithTLSConfig(*tls.Config)` | STARTTLS configuration for SMTP, or HTTPS transport TLS configuration for `NewHTTP`. The default requires TLS 1.2+ and verifies the server certificate. |
| `WithHTTPClient(*http.Client)` | HTTP client for the HTTPS submission transport. |
| `WithPoolSize(size int)` | Maximum pooled SMTP connections. Default 5. |
| `WithConnectTimeout(timeout time.Duration)` | TCP connect timeout. Default 30s. |
| `WithLocalName(name string)` | EHLO name. Default `localhost`. |

`DefaultAddressPort` is the Corbie submission port (587).

## Subpackages

- [`mail/webhook`](./webhook/README.md) verifies signed `corbie.http` endpoint calls
  made by routing scripts, and verifies and decodes signed notification webhook
  deliveries.
- [`mail/feedback`](./feedback/README.md) submits tenant spam/ham training and
  performs RFC 8058 one-click unsubscribes.
- [`mail/notify`](./notify/README.md) consumes the listener's client
  notification stream over NATS, using the listener's credential, downloads
  the raw message referenced by an accepted event, and reports sampled MTA
  routing-script faults.
- [`mail/mime`](./mime/README.md) parses inbound RFC 5322 messages into headers,
  addresses, bodies, and attachments.

## Server limits

The submission service enforces these limits; exceeding them returns an SMTP
error, an HTTPS refusal, or truncates the transaction:

- 25 MB maximum message size (advertised as `SIZE 26214400`).
- 998-byte maximum line length (RFC 5322). `Message` bodies over the limit are
  automatically quoted-printable encoded; `SendRaw` callers are responsible for
  their own line lengths.
- 100 envelope recipients per transaction, counting `Bcc` and recipients added
  by the routing script.
- Three `Received` headers retained.

Reserved headers (`DKIM-Signature`, `Return-Path`, `Authentication-Results`,
`Received-SPF`, ARC headers, and common spam/virus headers) are stripped by the
server and cannot be injected by the client. Only the first client `Received`
header is preserved.

## Development

```sh
go test ./mail/...
golangci-lint run ./mail/...
```
