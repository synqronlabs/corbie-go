# Corbie Endpoint Verification SDK

Verify signed Corbie endpoint calls made by routing scripts and notification
webhook deliveries.

Routing scripts call tenant-registered endpoints with `corbie.http`, and
listener webhook subscriptions POST client notification events to endpoints.
Corbie signs every call with the endpoint's signing secret. A `corbie.http` body
is defined by the script; a notification delivery body is a client notification
event.

## Install

```sh
go get github.com/synqronlabs/corbie-go/v2/mail/webhook
```

Requires Go 1.27.0 or later (see `go.mod`).

## Quick start

```go
package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/synqronlabs/corbie-go/v2/mail/webhook"
)

func main() {
	verifier, err := webhook.NewVerifier(webhook.WithSecret(signingSecret))
	if err != nil {
		log.Fatal(err)
	}

	http.HandleFunc("/corbie/risk-check", func(w http.ResponseWriter, r *http.Request) {
		if err := verifier.Verify(r); err != nil {
			status := http.StatusBadRequest
			switch {
			case errors.Is(err, webhook.ErrInvalidSignature):
				status = http.StatusUnauthorized
			case errors.Is(err, webhook.ErrBodyTooLarge):
				status = http.StatusRequestEntityTooLarge
			}
			http.Error(w, "invalid request", status)
			return
		}

		// The script decides the body; this endpoint owns its schema.
		var payload RiskCheck
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, "bad payload", http.StatusBadRequest)
			return
		}
		log.Printf("call from listener %s revision %s",
			r.Header.Get(webhook.HeaderListener), r.Header.Get(webhook.HeaderRevision))
		w.WriteHeader(http.StatusNoContent)
	})

	log.Fatal(http.ListenAndServe(":8080", nil))
}
```

The signing secret is shown only once, when the endpoint is created or its
secret is rotated. Store it securely and pass it to `WithSecret`. The secret is
used as literal key bytes; **do not base64-decode it**.

An endpoint configured with a stored credential is called with that credential
header instead of Corbie's signature. Those calls carry no `X-Corbie-*`
headers, so this package does not verify them; validate the credential your
endpoint expects instead.

An endpoint receives the `corbie.http` calls a routing script makes, and when a
webhook subscription is configured, the listener's notification events:
accepted messages, delivery attempts, and sampled routing-script faults. The
same events are available on the pull stream in [`mail/notify`](../notify/README.md).

### Notification webhook deliveries

A webhook subscription delivery is a `POST` whose body is the event JSON and
whose `X-Corbie-Event` header names the event type (`accepted`, `attempt`, or
`fault`). The signature scheme is identical. Use `VerifyEvent` to verify and
decode it into a `notify.Event`:

```go
verifier, err := webhook.NewVerifier(webhook.WithSecret(signingSecret))
if err != nil {
	log.Fatal(err)
}

http.HandleFunc("POST /corbie/events", func(w http.ResponseWriter, r *http.Request) {
	event, err := verifier.VerifyEvent(r)
	if err != nil {
		status := http.StatusBadRequest
		switch {
		case errors.Is(err, webhook.ErrInvalidSignature):
			status = http.StatusUnauthorized
		case errors.Is(err, webhook.ErrBodyTooLarge):
			status = http.StatusRequestEntityTooLarge
		}
		http.Error(w, "invalid request", status)
		return
	}
	switch {
	case event.Accepted != nil:
		log.Printf("accepted %s", event.Accepted.TaskID)
	case event.Attempt != nil:
		log.Printf("attempt %s: %s", event.Attempt.TaskID, event.Attempt.Status)
	case event.Fault != nil:
		log.Printf("script fault %s", event.Fault.Fault.Message)
	}
	w.WriteHeader(http.StatusNoContent)
})
```

The `X-Corbie-Webhook-ID` header identifies the event and is the same on every
retry, so it can be used to drop duplicates. Event types you do not recognize
should be ignored. Return any `2xx` status to acknowledge a delivery; anything
else is retried by Corbie. An endpoint with a stored credential receives its
credential header instead of the signature and `X-Corbie-*` headers.

## Verification

`Verify` reads, restores, and checks the request body, so the caller can decode
it afterwards. The signature covers the exact raw bytes, the public URL, and the
HTTP method; never let a body parser consume the bytes first. For an `http.Server`
request the authority is read from `Request.Host`; behind a proxy that rewrites
the host, set `Request.URL.Host` to the public host the sender called.

The signature is HMAC-SHA256 over this canonical string, with fields joined by
newlines (`\n`):

```text
{timestamp}
{request_id}
{METHOD}
{lowercase host, including port when present}
{escaped path plus raw query, or "/"}
{lowercase hex SHA-256 of the exact raw body}
```

| Header | Meaning |
| --- | --- |
| `X-Corbie-Webhook-ID` | The request ID. It is a fresh UUID for every call. |
| `X-Corbie-Timestamp` | Unix signing time, in seconds. |
| `X-Corbie-Signature` | `sha256=<lowercase hex HMAC>`. |
| `X-Corbie-Signature-Kid` | Signing key ID. |
| `X-Corbie-Listener` | The listener whose script made the call. Not signed. |
| `X-Corbie-Revision` | The script revision that made the call. Not signed. |
| `X-Corbie-Event` | Notification webhook deliveries only: `accepted`, `attempt`, or `fault`. Not signed. |

The timestamp is checked against the current time with a 5-minute tolerance by
default. Disable the check with `WithTolerance(0)`. Sign the raw bytes exactly
as received: re-serializing JSON changes the body hash and breaks verification.

The listener and revision headers identify the script call but are not part of
the signed canonical request. Treat them as context, not as an authorization
decision.

### Response statuses

Map verification failures onto HTTP responses:

| Failure | Status |
| --- | --- |
| Missing or malformed headers, stale timestamp, unknown key, invalid URL | `400` |
| Signature mismatch (`ErrInvalidSignature`) | `401` |
| Body exceeds `WithMaxBodyBytes` (`ErrBodyTooLarge`) | `413` |

### Key rotation

Pass the current secret with `WithSecret`, or register per-key secrets with
`WithKey` when more than one key is valid at once:

```go
verifier, err := webhook.NewVerifier(
	webhook.WithKey("whk_current", currentSecret),
	webhook.WithKey("whk_previous", previousSecret),
)
```

When key-specific secrets are configured, the `X-Corbie-Signature-Kid` header
must name one of them.

## Options

| Option | Description |
| --- | --- |
| `WithSecret(secret string)` | Signing secret, used as literal bytes. |
| `WithKey(kid, secret string)` | Per-key secret. Repeat to accept multiple keys. |
| `WithTolerance(d time.Duration)` | Maximum clock skew. Default 5m; `0` disables the timestamp check. |
| `WithMaxBodyBytes(n int64)` | Maximum body size read by `Verify`. Default 1 MiB. |

`ErrInvalidSignature` is returned when the HMAC does not match, and
`ErrBodyTooLarge` when the body exceeds `WithMaxBodyBytes`. Missing or malformed
headers return descriptive errors. Use `errors.Is` to classify them.

## Development

```sh
go test ./mail/webhook/...
golangci-lint run ./mail/webhook/...
```
