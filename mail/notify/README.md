# Corbie Client Notifications SDK

A Go client for the Corbie client notification stream. It consumes the durable
mail events a listener publishes over NATS JetStream, using that listener's own
credential.

The notification stream is Corbie's pull channel for mail events. An accepted
message and every delivery attempt arrive here, and a routing script that wants
to push to its own service calls that service with `corbie.http`.

The same events can also be delivered over signed HTTP webhooks by creating a
listener webhook subscription with the `admin` SDK and verifying deliveries with
[`mail/webhook`](../webhook/README.md). `notify.DecodeEvent` also decodes an
event from its kind and raw JSON body.

## Install

```sh
go get github.com/synqronlabs/corbie-go/v2/mail/notify
```

Requires Go 1.27.0 or later (see `go.mod`).

## Before you connect

Notifications are off by default. Enable them for a listener with the `admin`
SDK and read back the coordinates the client needs:

```go
res, err := adminClient.UpdateListenerNotifications(ctx, &api.UpdateListenerNotificationsRequest{
	Enabled: true,
}, api.UpdateListenerNotificationsParams{Slug: "acme", ListenerID: listenerID})
```

Enabling creates the listener's durable consumer. The read returns:

| Field | Meaning |
| --- | --- |
| `enabled` | Whether the listener publishes events. |
| `subject` | The subject prefix the listener's events are published on. |
| `consumer` | The durable pull consumer a client binds to. |

The consumer name is also derivable as `notify-<listener_id>`, which is what
`notify.WithListener` uses by default.

## Connecting

```go
client, err := notify.New(
	notify.WithURL("wss://nats.corbie.sh"),
	notify.WithCredentials("crb_tx_ab12cd34ef56", "your-credential-secret"),
	notify.WithListener(listenerID),
)
if err != nil {
	return err
}
defer client.Close()
```

The URL is the client-facing NATS WebSocket endpoint. Authentication reuses the
listener credential: the username is the NATS user name and the secret is the
password. The server authorizes the connection through its auth callout and
grants it only its own consumer's pull, info, and acknowledgement subjects plus
a per-listener inbox prefix.

`New` connects immediately, so an invalid or revoked credential fails here
rather than on the first event. After a successful connection the client
reconnects indefinitely if the tier is unreachable, and the consumer resumes
from its acknowledgement floor. Use `notify.WithConsumer` to bind to the exact consumer
name the control plane reported instead of the derived default.

## Consuming events

`Consume` dispatches each decoded event to a handler and manages
acknowledgement:

- a handler that returns `nil` acknowledges the event;
- a handler that returns another error leaves the event unacknowledged, and the
  server redelivers it with exponential backoff;
- a handler that returns `notify.ErrStop` acknowledges the event and stops
  consumption;
- an event the SDK cannot decode is terminated so it cannot poison the stream,
  and `Consume` stops with a `*notify.DecodeError` unless an error handler has
  been set.

```go
return client.Consume(ctx, func(ctx context.Context, event notify.Event) error {
	switch {
	case event.Accepted != nil:
		return handleAccepted(ctx, event.Accepted)
	case event.Attempt != nil:
		return handleAttempt(ctx, event.Attempt)
	}
	return nil
})
```

`Consume` returns `ctx.Err()` when the context is cancelled, `notify.ErrClosed`
when the client is closed, and a wrapped terminal error if the consumer stops on
its own.

## Iterating events

`Events` is the lower-level form for callers that want to acknowledge each event
themselves:

```go
iterator, err := client.Events(ctx)
if err != nil {
	return err
}
defer iterator.Close()

for iterator.Next() {
	event := iterator.Event()
	if err := process(event); err != nil {
		_ = iterator.Nak()
		continue
	}
	if err := iterator.Ack(); err != nil {
		return err
	}
}
if err := iterator.Err(); err != nil {
	return err
}
```

`Nak` redelivers immediately; `NakWithDelay` redelivers after a delay; `Term`
tells the server never to redeliver the event. An event left unacknowledged is
redelivered after the consumer's acknowledgement timeout.

## Events

Accepted, attempt, and fault events arrive on the listener's single durable
consumer. The event kind is the final token of the NATS subject (`accepted`,
`attempt`, or `fault`). When the subject is unavailable or unrecognized, the
decoder probes the body: an attempt carries a `channel`, an accepted event
carries a `routing_decision`, and a fault event carries a top-level `fault`.

### Accepted events

An accepted event is decoded into `*notify.AcceptedMessage`: task and listener
identifiers, the Corbie message reference, acceptance and occurrence
timestamps, the routing-script decision, verdicts, the SMTP envelope, the parsed
message summary and headers, and raw-message access.

`MessageRef` is how an event is joined to a send the caller already performed.
For an outbound listener it is the value a `Send` reported as
`Result.MessageRef`, so an accepted event or attempt can be matched to the
submission that produced it without inspecting headers or guessing from
recency. `TaskID` is derived rather than reported and is not stable across a
fan-out, so it is not a substitute.

`RoutingDecision` records what the listener's Lua routing script did:

| Field | Meaning |
| --- | --- |
| `TerminalAction` | The resolved terminal action, as a `notify.TerminalAction`. |
| `UsedListenerDefault` | Whether the listener-type default applied because no script ran, the script staged no terminal, or it faulted. |
| `ScriptRevisionID`, `ScriptRevision` | The published revision that ran. Both are empty/zero when no script ran. |
| `Intents` | Executed non-terminal effects, in call order. |
| `Skipped` | Non-terminal effects skipped by an execution-time check, with the reason. |
| `Log` | The script's `corbie.log` lines, at most 8 lines of 256 bytes each. |
| `Fault` | The stable fault reason, message, and script line, when the default applied after a fault. |
| `HTTPCalls` | Every `corbie.http` audit record: endpoint, status, duration, sizes, error, and `Cached` when an identical earlier call in the same transaction answered it. Response bodies are never recorded. |

```go
if event.Accepted != nil {
	decision := event.Accepted.RoutingDecision
	fmt.Println(decision.TerminalAction, decision.ScriptRevision)
	for _, line := range decision.Log {
		fmt.Println("script:", line)
	}
	if decision.Fault != nil {
		fmt.Println("script fault:", decision.Fault.Reason, decision.Fault.Message)
	}
}
```

Raw-message access is granted to MTA listeners only; a submission listener's
accepted event leaves `RawEmail` empty. The embedded token is scoped to that
one message and outlives the stream's 24-hour retention window.

```go
if event.Accepted.RawEmail.AccessToken != "" {
	raw, err := event.Accepted.RawEmail.Fetch(ctx, nil)
	if err != nil {
		return err
	}
	_ = raw // exact RFC 822 bytes; verified against size and SHA-256
}
```

Treat `RawEmail.AccessToken` as a secret and do not log it. To decode the
downloaded bytes into headers, addresses, bodies, and attachments, use
[`mail/mime`](../mime/README.md): `mime.ParseEmail` parses bytes you already
hold, and `mime.FetchAndParseRawEmail` downloads and parses in one step.

### Attempt events

An attempt event reports one delivery attempt for an accepted message. A routing
script that stages several effects reports each one, so one inbound message
whose script forwards and archives produces an attempt event for each.
`AttemptEvent.Channel` names the worker:

| `Channel` | Reported by |
| --- | --- |
| `notify.ChannelSMTP` | SMTP delivery |
| `notify.ChannelS3` | Object-storage write |

Every attempt carries `CorrelationID`, which is the `TaskID` of the accepted
event for the message the attempt stems from. A submission listener's attempts
already share the accepted event's `TaskID`. Every attempt also carries
`MessageRef`, the message reference of the send, which groups the attempts of a
fan-out without resolving their accepted events first.

`AttemptEvent.Status` is one of `attempted`, `delivered`, `deferred`, `failed`,
`expired`, or `suppressed` (SMTP only). The SMTP fields (`SourceIP`,
`DestinationDomain`, `RemoteHost`, `SMTPCode`, `EnhancedStatusCode`, `Reason`,
`RemoteResponse`, `CorrelationTaskID`) are meaningful for `smtp` attempts. The
storage fields (`StorageRef`, `BucketName`, `ObjectKey`, `EndpointHost`,
`StatusCode`, `ErrorCode`) are meaningful for `s3` attempts, where `StatusCode`
is the storage HTTP response status.

### Fault events

An MTA listener's routing-script fault defers the message with a `451 4.3.0`
reply, so no accepted event exists. `*notify.FaultEvent` carries the deferred
transaction's `MessageRef`, envelope `MailFrom`, faulted `Recipient`, the
`SMTPResponse` the sender received, the script revision, the `Fault` reason and
message, the script's `Log` lines, and every `HTTPCalls` audit record.

Fault events are sampled: each smtp-mta replica publishes at most one per script
revision per minute. `SuppressedFaults` counts that revision's faults the
replica did not report since its previous event, so one sample explains a broken
revision without flooding the stream.

```go
if event.Fault != nil {
	fault := event.Fault
	fmt.Println(fault.ScriptRevision, fault.Fault.Reason, fault.SuppressedFaults)
	for _, call := range fault.HTTPCalls {
		fmt.Println(call.Endpoint, call.Status, call.Cached)
	}
}
```

## Retention and delivery

The stream keeps events for 24 hours from creation regardless of
acknowledgement. Acknowledging stops redelivery; it does not remove the event.
A client that is offline longer than the retention window cannot recover the
gap. Connections that share one listener credential share one consumer, so
events are distributed between them rather than duplicated to each.

## Options

| Option | Description |
| --- | --- |
| `WithURL(url string)` | Required. Client-facing NATS WebSocket URL (`ws://` or `wss://`). |
| `WithCredentials(username, secret string)` | Required. Listener credential. |
| `WithListener(listenerID string)` | Required. Listener whose events are consumed. |
| `WithConsumer(name string)` | Override the durable consumer name. |
| `WithTLSConfig(*tls.Config)` | WebSocket TLS configuration, for example to trust a private CA. |
| `WithConnectTimeout(timeout time.Duration)` | Connect timeout. Default 10s. |
| `WithErrorHandler(func(error))` | Non-fatal connection and decode errors. |

## Development

```sh
go test ./mail/notify/...
golangci-lint run ./mail/notify/...
```
