package notify

import "fmt"

// Kind identifies which kind of notification an [Event] carries.
type Kind string

const (
	// KindAccepted is a message the listener accepted and whose routing-script
	// decision was resolved.
	KindAccepted Kind = "accepted"
	// KindAttempt is one delivery attempt for an accepted message on an egress
	// channel.
	KindAttempt Kind = "attempt"
	// KindFault reports that an MTA listener's routing script faulted and the
	// message was deferred, so no accepted event exists to carry the fault.
	KindFault Kind = "fault"
)

// Channel identifies the egress worker that produced an [AttemptEvent].
type Channel string

const (
	// ChannelSMTP is an SMTP delivery attempt.
	ChannelSMTP Channel = "smtp"
	// ChannelS3 is an object-storage write attempt.
	ChannelS3 Channel = "s3"
)

// StatusOutcome is the lifecycle state reported by an attempt event.
type StatusOutcome string

const (
	// StatusAttempted means a delivery attempt started.
	StatusAttempted StatusOutcome = "attempted"
	// StatusDelivered means the destination accepted the message.
	StatusDelivered StatusOutcome = "delivered"
	// StatusDeferred means the destination temporarily rejected the message.
	StatusDeferred StatusOutcome = "deferred"
	// StatusFailed means delivery failed permanently.
	StatusFailed StatusOutcome = "failed"
	// StatusExpired means the delivery deadline passed before success.
	StatusExpired StatusOutcome = "expired"
	// StatusSuppressed means delivery was skipped by a suppression rule. It is
	// reported for SMTP deliveries only.
	StatusSuppressed StatusOutcome = "suppressed"
)

// TerminalAction is the final routing action a listener's script resolved.
// Values are the Corbie worker enum names.
type TerminalAction string

const (
	// TerminalActionUnspecified means the server did not record a terminal
	// action.
	TerminalActionUnspecified TerminalAction = "TERMINAL_ACTION_TYPE_UNSPECIFIED"
	// TerminalActionDeliverDedicated delivers through a dedicated IP pool.
	TerminalActionDeliverDedicated TerminalAction = "TERMINAL_ACTION_TYPE_DELIVER_DEDICATED"
	// TerminalActionSmarthostRelay relays through the configured smarthost.
	TerminalActionSmarthostRelay TerminalAction = "TERMINAL_ACTION_TYPE_SMARTHOST_RELAY"
	// TerminalActionDeliverWebhook delivered to a webhook endpoint.
	//
	// Deprecated: DELIVER_WEBHOOK was removed with webhook delivery. The value
	// is retained because the wire enum keeps it for compatibility.
	TerminalActionDeliverWebhook TerminalAction = "TERMINAL_ACTION_TYPE_DELIVER_WEBHOOK"
	// TerminalActionSMTPForward forwards the message to an SMTP destination.
	TerminalActionSMTPForward TerminalAction = "TERMINAL_ACTION_TYPE_SMTP_FORWARD"
	// TerminalActionRelay relays the message to another MX.
	TerminalActionRelay TerminalAction = "TERMINAL_ACTION_TYPE_RELAY"
	// TerminalActionS3Store stores the message in object storage.
	TerminalActionS3Store TerminalAction = "TERMINAL_ACTION_TYPE_S3_STORE"
	// TerminalActionAutoReply sends an automatic reply.
	TerminalActionAutoReply TerminalAction = "TERMINAL_ACTION_TYPE_AUTO_REPLY"
	// TerminalActionDrop accepts and discards the message.
	TerminalActionDrop TerminalAction = "TERMINAL_ACTION_TYPE_DROP"
	// TerminalActionReject rejects the message.
	TerminalActionReject TerminalAction = "TERMINAL_ACTION_TYPE_REJECT"
	// TerminalActionDeliver delivers the message normally.
	TerminalActionDeliver TerminalAction = "TERMINAL_ACTION_TYPE_DELIVER"
	// TerminalActionSRSReturn handles a DSN at an SRS return address.
	TerminalActionSRSReturn TerminalAction = "TERMINAL_ACTION_TYPE_SRS_RETURN"
	// TerminalActionLocalDSN generates a local DSN.
	TerminalActionLocalDSN TerminalAction = "TERMINAL_ACTION_TYPE_LOCAL_DSN"
)

// RoutingIntentKind is the kind of effect a routing script staged.
type RoutingIntentKind string

const (
	// RoutingIntentHeaderSet sets a header to a single value.
	RoutingIntentHeaderSet RoutingIntentKind = "header.set"
	// RoutingIntentHeaderAppend appends a header occurrence.
	RoutingIntentHeaderAppend RoutingIntentKind = "header.append"
	// RoutingIntentHeaderRemove removes every occurrence of a header.
	RoutingIntentHeaderRemove RoutingIntentKind = "header.remove"
	// RoutingIntentRecipientAdd adds an envelope recipient. Submission
	// listeners only.
	RoutingIntentRecipientAdd RoutingIntentKind = "recipients.add"
	// RoutingIntentArchiveS3 archives the message to object storage. MTA
	// listeners only.
	RoutingIntentArchiveS3 RoutingIntentKind = "archive.s3"
	// RoutingIntentForwardSMTP sends a copy to an SMTP forward destination.
	// MTA listeners only.
	RoutingIntentForwardSMTP RoutingIntentKind = "forward.smtp"
	// RoutingIntentDeliverShared delivers through the platform shared pool.
	RoutingIntentDeliverShared RoutingIntentKind = "deliver.shared"
	// RoutingIntentDeliverDedicated delivers through a dedicated IP pool.
	RoutingIntentDeliverDedicated RoutingIntentKind = "deliver.dedicated"
	// RoutingIntentDeliverSmarthost delivers through a smarthost relay.
	RoutingIntentDeliverSmarthost RoutingIntentKind = "deliver.smarthost"
	// RoutingIntentRelaySMTP relays the message through a smarthost.
	RoutingIntentRelaySMTP RoutingIntentKind = "relay.smtp"
	// RoutingIntentReply sends an automatic reply from a template.
	RoutingIntentReply RoutingIntentKind = "reply"
	// RoutingIntentDrop accepts and discards the message.
	RoutingIntentDrop RoutingIntentKind = "drop"
	// RoutingIntentReject rejects the transaction with a 5xx reply.
	RoutingIntentReject RoutingIntentKind = "reject"
	// RoutingIntentDefer defers the transaction with a 4xx reply.
	RoutingIntentDefer RoutingIntentKind = "defer"
)

// Event is a decoded client notification. Exactly one of the payload fields is
// non-nil, matching Kind.
type Event struct {
	// Kind identifies the payload shape.
	Kind Kind
	// Accepted is set for an accepted-message event.
	Accepted *AcceptedMessage
	// Attempt is set for a delivery-attempt event.
	Attempt *AttemptEvent
	// Fault is set for a routing-script fault event.
	Fault *FaultEvent
}

// AcceptedMessage is a message a listener accepted.
//
// The event is published after acceptance and after the routing script
// resolved, including when the terminal drops the message: acceptance and
// disposal are separate facts.
type AcceptedMessage struct {
	// TaskID identifies the delivery task, stable across retries.
	TaskID string `json:"task_id"`
	// TenantID is the owning tenant.
	TenantID string `json:"tenant_id"`
	// ListenerID is the listener that accepted the message.
	ListenerID string `json:"listener_id"`
	// MessageRef is the Corbie message reference. For an outbound listener it
	// is the value the submission reply reported as message_ref=, so an event
	// can be joined to the send that produced it.
	MessageRef string `json:"message_ref,omitempty"`
	// Attempt is the delivery attempt number, starting at 1.
	Attempt uint64 `json:"attempt"`
	// AcceptedAtUTC is the Unix time, in seconds, when Corbie accepted the
	// message.
	AcceptedAtUTC int64 `json:"accepted_at_utc"`
	// OccurredAtUTC is the Unix time, in seconds, when the event was built.
	OccurredAtUTC int64 `json:"occurred_at_utc"`
	// RoutingDecision records what the listener's routing script did for this
	// message.
	RoutingDecision RoutingDecision `json:"routing_decision"`
	// Verdicts carries spam and malware scan results when scanning ran.
	Verdicts *Verdicts `json:"verdicts,omitempty"`
	// Envelope is the SMTP envelope.
	Envelope Envelope `json:"envelope"`
	// Message summarizes the parsed message headers.
	Message MessageSummary `json:"message"`
	// Headers lists every message header sorted by name in the producer's
	// order.
	Headers []HeaderField `json:"headers"`
	// RawEmail grants time-limited access to the raw RFC 822 message.
	//
	// Raw-message access is granted to MTA listeners only. A submission
	// listener's event leaves every field empty, and [RawEmail.Fetch] reports
	// an error for it.
	RawEmail RawEmail `json:"raw_email"`
}

// RoutingDecision records what a listener's routing script did for one
// accepted message.
//
// It contains the terminal action, the revision that produced it, the executed
// and skipped non-terminal effects, the script's own log lines, and any fault,
// so a tenant can debug routing from the event stream alone.
type RoutingDecision struct {
	// TerminalAction is the resolved terminal action. Values are the Corbie
	// worker enum names; see the TerminalAction constants.
	TerminalAction TerminalAction `json:"terminal_action"`
	// UsedListenerDefault reports whether the listener-type default applied.
	//
	// The default applies when the listener has no published script, the script
	// staged no terminal, or the script faulted. Submission listeners default to
	// shared-pool delivery; MTA listeners default to dropping the message.
	UsedListenerDefault bool `json:"used_listener_default"`
	// ScriptRevisionID is the published script revision that ran. It is empty
	// when no script ran.
	ScriptRevisionID string `json:"script_revision_id,omitempty"`
	// ScriptRevision is the published script revision number that ran.
	// Revision numbers start at 1, so it is zero when no script ran.
	ScriptRevision int32 `json:"script_revision,omitempty"`
	// Intents holds the non-terminal effects that executed with the terminal,
	// in call order. The terminal effect itself is described by
	// TerminalAction.
	Intents []RoutingIntent `json:"intents"`
	// Skipped holds non-terminal effects skipped by an execution-time check.
	Skipped []RoutingSkip `json:"skipped,omitempty"`
	// Log holds the script's corbie.log lines, in order.
	//
	// At most 8 lines of 256 bytes each, with CR and LF escaped by the platform.
	// A fault adds a synthesized line, so this is populated even when the
	// script failed.
	Log []string `json:"log"`
	// Fault is the fault that made the listener-type default apply.
	Fault *RoutingFault `json:"fault,omitempty"`
	// HTTPCalls holds every corbie.http call the invocation made. At most two.
	HTTPCalls []RoutingHTTPCall `json:"http_calls,omitempty"`
}

// RoutingIntent is one effect a routing script staged.
//
// The wire shape is one flat object whose populated fields depend on Kind.
// Keeping that shape means a kind the server adds still decodes without losing
// its fields.
type RoutingIntent struct {
	// Kind is the effect kind. See the RoutingIntentKind constants.
	Kind RoutingIntentKind `json:"kind"`
	// Header is the header name for header.set, header.append, and
	// header.remove.
	Header string `json:"header,omitempty"`
	// Value is the header value for header.set and header.append.
	Value string `json:"value,omitempty"`
	// Address is the recipient address for recipients.add.
	Address string `json:"address,omitempty"`
	// Ref is the destination reference for forward, relay, deliver:smarthost,
	// and archive.
	Ref string `json:"ref,omitempty"`
	// Pool is the dedicated IP pool reference for delivery kinds that accept
	// one.
	Pool string `json:"pool,omitempty"`
	// Key is the object key for archive.s3.
	Key string `json:"key,omitempty"`
	// Template is the template reference for reply.
	Template string `json:"template,omitempty"`
	// Code is the SMTP reply code for reject and defer.
	Code int32 `json:"code,omitempty"`
	// Enhanced is the RFC 3463 enhanced status code for reject and defer.
	Enhanced string `json:"enhanced,omitempty"`
	// Text is the reply text for reject and defer.
	Text string `json:"text,omitempty"`
	// Reason is the machine-readable reason recorded for the effect.
	Reason string `json:"reason,omitempty"`
}

// RoutingSkip is a non-terminal effect that an execution-time check skipped.
type RoutingSkip struct {
	// Intent is the effect that was skipped.
	Intent RoutingIntent `json:"intent"`
	// Reason explains why it was skipped, for example a header covered by a
	// passing signature.
	Reason string `json:"reason"`
}

// RoutingFault explains why a routing script faulted and the listener-type
// default applied.
//
// Message may contain tenant-authored text. Do not treat it as trusted markup
// or interpolate it into a log line unchecked.
type RoutingFault struct {
	// Reason is the stable fault reason, for example "quarantined" or
	// "routing_budget_exhausted".
	Reason string `json:"reason"`
	// Message is the human-readable failure description.
	Message string `json:"message"`
	// Line is the script line that faulted, when the fault has a source
	// position.
	Line int32 `json:"line,omitempty"`
}

// RoutingHTTPCall is the audit record of one corbie.http call.
//
// Response bodies are never recorded. Status is zero when the request did not
// produce an HTTP response.
type RoutingHTTPCall struct {
	// Endpoint is the endpoint reference the script named.
	Endpoint string `json:"endpoint"`
	// Status is the HTTP response status, or zero when no response was
	// received.
	Status int32 `json:"status"`
	// DurationMS is the wall-clock duration of the call in milliseconds.
	DurationMS int64 `json:"duration_ms"`
	// RequestBytes is the request body size in bytes.
	RequestBytes int32 `json:"request_bytes"`
	// ResponseBytes is the response body size in bytes, capped by the
	// platform.
	ResponseBytes int32 `json:"response_bytes"`
	// Error is the transport failure description, when the call failed.
	Error string `json:"error,omitempty"`
	// Cached reports that an identical earlier call in the same transaction
	// answered this one, so the endpoint was called only once for both.
	Cached bool `json:"cached,omitempty"`
}

// Verdicts carries spam and malware scan results.
type Verdicts struct {
	// Action is the scanner action description.
	Action string `json:"action"`
	// Score is the spam score that was assigned.
	Score float64 `json:"score"`
	// RequiredScore is the threshold the message was compared against.
	RequiredScore float64 `json:"required_score"`
	// IsSpam reports whether the message was classified as spam.
	IsSpam bool `json:"is_spam"`
	// HasMalware reports whether malware was detected.
	HasMalware bool `json:"has_malware"`
	// MalwareNames lists the detected malware signatures.
	MalwareNames []string `json:"malware_names"`
	// IsSkipped reports whether scanning was skipped.
	IsSkipped bool `json:"is_skipped"`
	// Error is the scanner error, when scanning failed.
	Error string `json:"error"`
}

// Envelope is the SMTP envelope of an accepted message.
type Envelope struct {
	// MailFrom is the envelope sender. It may be empty for a null reverse-path.
	MailFrom string `json:"mail_from"`
	// RcptTo lists the envelope recipients.
	RcptTo []string `json:"rcpt_to"`
}

// MessageSummary summarizes the parsed message headers.
type MessageSummary struct {
	// Subject is the decoded Subject header.
	Subject string `json:"subject,omitempty"`
	// From holds the decoded From mailboxes.
	From []string `json:"from,omitempty"`
	// To holds the decoded To mailboxes.
	To []string `json:"to,omitempty"`
	// Cc holds the decoded Cc mailboxes.
	Cc []string `json:"cc,omitempty"`
	// MessageID is the Message-ID header.
	MessageID string `json:"message_id,omitempty"`
	// Date is the raw Date header.
	Date string `json:"date,omitempty"`
}

// HeaderField is one message header occurrence.
type HeaderField struct {
	// Name is the header field name.
	Name string `json:"name"`
	// Value is the header field value.
	Value string `json:"value"`
}

// RawEmail grants time-limited access to the raw RFC 822 message.
//
// Use [RawEmail.Fetch] to download the content. Raw-message access is granted
// to MTA listeners only, so every field is empty on a submission listener's
// accepted event.
type RawEmail struct {
	// URL is the message download URL, or empty without raw-message access.
	URL string `json:"url"`
	// TokenType is the authorization scheme, normally "Bearer".
	TokenType string `json:"token_type"`
	// AccessToken is the bearer token for the download URL, or empty without
	// raw-message access. Treat it as a secret and do not log it.
	AccessToken string `json:"access_token"`
	// ExpiresAtUTC is the Unix time, in seconds, when the token expires.
	ExpiresAtUTC int64 `json:"expires_at_utc"`
	// SizeBytes is the raw message size in bytes.
	SizeBytes int64 `json:"size_bytes"`
	// SHA256Hex is the lowercase hex SHA-256 of the raw message bytes.
	SHA256Hex string `json:"sha256_hex"`
	// ContentType is the parsed message media type.
	ContentType string `json:"content_type,omitempty"`
}

// FaultEvent reports that an MTA listener's routing script faulted and the
// message was deferred with a 4xx reply, so no accepted event exists to carry
// the fault.
//
// Fault events are sampled: each smtp-mta replica publishes at most one per
// script revision per minute. SuppressedFaults counts the faults of the same
// revision the producer did not report since its previous fault event, so one
// sample explains a broken revision without flooding the stream.
type FaultEvent struct {
	// TenantID is the owning tenant.
	TenantID string `json:"tenant_id"`
	// ListenerID is the MTA listener whose script faulted.
	ListenerID string `json:"listener_id"`
	// MessageRef is the Corbie message reference of the deferred transaction.
	MessageRef string `json:"message_ref"`
	// OccurredAtUTC is the Unix time, in seconds, when the fault was reported.
	OccurredAtUTC int64 `json:"occurred_at_utc"`
	// ScriptRevisionID is the published script revision that faulted.
	ScriptRevisionID string `json:"script_revision_id"`
	// ScriptRevision is the revision number that faulted.
	ScriptRevision int32 `json:"script_revision"`
	// MailFrom is the envelope sender. It may be empty for a null reverse-path.
	MailFrom string `json:"mail_from"`
	// Recipient is the recipient context whose routing faulted.
	Recipient string `json:"recipient"`
	// SMTPResponse is the reply the sender received, for example a 451
	// deferral.
	SMTPResponse string `json:"smtp_response"`
	// Fault is the stable fault reason, message, and script line.
	Fault RoutingFault `json:"fault"`
	// Log holds the script's corbie.log lines, in order.
	Log []string `json:"log"`
	// HTTPCalls holds every corbie.http call the invocation made.
	HTTPCalls []RoutingHTTPCall `json:"http_calls,omitempty"`
	// SuppressedFaults counts same-revision faults the producer did not report
	// since its previous fault event.
	SuppressedFaults uint64 `json:"suppressed_faults"`
}

// AttemptEvent is one delivery attempt for an accepted message.
//
// Channel names the worker that produced the event; the remaining fields
// describe that channel's protocol and are zero when they do not apply. A
// routing script that stages several effects reports each one, so a message
// can produce more than one attempt event. Every attempt carries a
// CorrelationID that points at the TaskID of the accepted event for the
// message it stems from, which is how an attempt joins back to its acceptance.
type AttemptEvent struct {
	// Channel names the egress worker that produced the attempt.
	Channel Channel `json:"channel"`
	// TaskID is the delivery task. For a submission listener it equals the
	// accepted event's TaskID.
	TaskID string `json:"task_id"`
	// TenantID is the owning tenant.
	TenantID string `json:"tenant_id"`
	// ListenerID is the source listener.
	ListenerID string `json:"listener_id"`
	// MessageRef is the Corbie message reference of the message this attempt
	// belongs to.
	MessageRef string `json:"message_ref,omitempty"`
	// CorrelationID is the TaskID of the accepted event for the message, when
	// one was recorded.
	CorrelationID string `json:"correlation_id,omitempty"`
	// Status is the attempt outcome.
	Status StatusOutcome `json:"status"`
	// Attempt is the delivery attempt number, starting at 1.
	Attempt uint64 `json:"attempt"`
	// AcceptedAtUTC is the Unix time, in seconds, when Corbie accepted the
	// message.
	AcceptedAtUTC int64 `json:"accepted_at_utc,omitempty"`
	// OccurredAtUTC is the Unix time, in seconds, when the attempt was built.
	OccurredAtUTC int64 `json:"occurred_at_utc"`

	// SourceIP is the SMTP egress source address, when known.
	SourceIP string `json:"source_ip,omitempty"`
	// DestinationDomain is the recipient domain for an SMTP attempt.
	DestinationDomain string `json:"destination_domain,omitempty"`
	// RemoteHost is the remote MTA hostname, when known.
	RemoteHost string `json:"remote_host,omitempty"`
	// SMTPCode is the remote SMTP reply code.
	SMTPCode int `json:"smtp_code,omitempty"`
	// EnhancedStatusCode is the RFC 3463 enhanced status code.
	EnhancedStatusCode string `json:"enhanced_status_code,omitempty"`
	// Reason is the bounded, machine-readable delivery classification.
	Reason string `json:"reason,omitempty"`
	// RemoteResponse is the remote reply text, truncated by the server.
	RemoteResponse string `json:"remote_response,omitempty"`
	// CorrelationTaskID links a generated DSN back to its original task.
	CorrelationTaskID string `json:"correlation_task_id,omitempty"`

	// StorageRef identifies the storage integration for an s3 attempt.
	StorageRef string `json:"storage_ref,omitempty"`
	// BucketName is the destination bucket for an s3 attempt.
	BucketName string `json:"bucket_name,omitempty"`
	// ObjectKey is the stored object key for an s3 attempt.
	ObjectKey string `json:"object_key,omitempty"`
	// EndpointHost is the storage endpoint host for an s3 attempt.
	EndpointHost string `json:"endpoint_host,omitempty"`
	// ErrorCode is the storage provider error code, when one was returned.
	ErrorCode string `json:"error_code,omitempty"`

	// StatusCode is the storage HTTP response status for an s3 attempt.
	StatusCode int `json:"status_code,omitempty"`
	// Message describes the failure, truncated by the server.
	Message string `json:"message,omitempty"`
	// NextRetryAtUTC is the Unix time, in seconds, of the next attempt when the
	// attempt will be retried.
	NextRetryAtUTC int64 `json:"next_retry_at_utc,omitempty"`
}

// DecodeError reports an event body that could not be decoded. It is returned
// when a notification does not match the SDK's payload model, which normally
// means the SDK is older than the server that produced it.
type DecodeError struct {
	// Subject is the notification subject the body was published to.
	Subject string
	// Err is the underlying decode failure.
	Err error
}

// Error implements the error interface.
func (e *DecodeError) Error() string {
	return fmt.Sprintf("notify: decode %q: %v", e.Subject, e.Err)
}

// Unwrap returns the underlying decode failure.
func (e *DecodeError) Unwrap() error { return e.Err }
