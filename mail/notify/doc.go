// Package notify consumes Corbie client notification events over NATS.
//
// The notification stream is Corbie's pull channel for mail events; the same
// events can also be delivered over signed HTTP webhooks by configuring a
// listener webhook subscription and using
// [github.com/synqronlabs/corbie-go/v2/mail/webhook.Verifier.VerifyEvent]. When
// notifications are enabled for a listener, Corbie publishes every accepted
// message, every delivery attempt, and sampled MTA routing-script faults to
// that listener's durable JetStream consumer. Each event is durable and
// acknowledged as it is consumed, and an event that is not acknowledged is
// redelivered until its 24-hour retention window expires. [Client] reads one
// listener's events from the per-listener durable consumer that the control
// plane creates when the setting is enabled.
//
// The connection authenticates with the listener's existing API key: the key
// prefix is the NATS user name and the key secret is the password. The server
// authorizes the connection through its auth callout and grants it only its own
// consumer's pull, info, and acknowledgement subjects and a per-listener
// inbox prefix.
//
// A minimal consumer looks like:
//
//	client, err := notify.New(
//		notify.WithURL("wss://nats.corbie.sh"),
//		notify.WithCredentials("crb_tx_ab12cd34ef56", "your-api-key-secret"),
//		notify.WithListener(listenerID),
//	)
//	if err != nil {
//		return err
//	}
//	defer client.Close()
//
//	return client.Consume(ctx, func(ctx context.Context, event notify.Event) error {
//		switch {
//		case event.Accepted != nil:
//			log.Printf("accepted %s: %s", event.Accepted.TaskID,
//				event.Accepted.RoutingDecision.TerminalAction)
//		case event.Attempt != nil:
//			log.Printf("attempt %s: %s", event.Attempt.TaskID, event.Attempt.Status)
//		case event.Fault != nil:
//			log.Printf("script fault %s: %s", event.Fault.ScriptRevisionID,
//				event.Fault.Fault.Message)
//		}
//		return nil
//	})
//
// [Client.Consume] acknowledges an event when its handler returns nil, retries
// it with backoff when the handler returns an error, and stops cleanly when the
// handler returns [ErrStop]. [Client.Events] is a lower-level iterator for
// callers that want to acknowledge each event themselves.
//
// An accepted event carries the parsed message, the SMTP envelope, the routing
// script's decision, and raw-message access that [RawEmail.Fetch] downloads for
// an MTA listener. The decision records the terminal action, the script
// revision, the executed and skipped effects, the script's own log lines, and
// any fault, so routing can be debugged from the stream alone. Attempt events
// are described by [AttemptEvent]: one event per egress effect a routing script
// triggered. A fault event is described by [FaultEvent]: an MTA script fault
// defers the message, so no accepted event exists, and the producer samples one
// fault per revision per minute.
//
// The consumer and its subject are managed by the control plane. Read them,
// including the durable consumer name, with
// [github.com/synqronlabs/corbie-go/v2/admin.Client.GetListenerNotifications]
// and enable them with
// [github.com/synqronlabs/corbie-go/v2/admin.Client.UpdateListenerNotifications].
package notify
