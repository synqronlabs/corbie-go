package notify

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// DecodeEvent decodes one notification event from its kind and raw JSON body.
//
// kind is the event type, such as "accepted", "attempt", or "fault", as
// carried by the webhook X-Corbie-Event header or the final token of the
// notification subject. When kind is empty or not recognized, the body is
// probed for its shape.
func DecodeEvent(kind string, body []byte) (Event, error) {
	kind = strings.TrimSpace(kind)
	return decodeKind(kind, kind, body)
}

// decodeEvent decodes one notification body. The event kind is the final token
// of the subject; when it is not recognized, the body is probed instead.
func decodeEvent(subject string, body []byte) (Event, error) {
	return decodeKind(subjectKind(subject), subject, body)
}

// decodeKind decodes body using kind, falling back to probing when kind is not
// recognized. subject identifies the event in decode errors.
func decodeKind(kind, subject string, body []byte) (Event, error) {
	switch kind {
	case string(KindAccepted):
		return decodeAccepted(subject, body)
	case string(KindAttempt):
		return decodeAttempt(subject, body)
	case string(KindFault):
		return decodeFault(subject, body)
	}
	switch probeKind(body) {
	case KindAccepted:
		return decodeAccepted(subject, body)
	case KindAttempt:
		return decodeAttempt(subject, body)
	case KindFault:
		return decodeFault(subject, body)
	default:
		return Event{}, &DecodeError{Subject: subject, Err: errors.New("unrecognized notification body")}
	}
}

// decodeAccepted decodes an accepted-message body and its routing decision.
func decodeAccepted(subject string, body []byte) (Event, error) {
	var payload AcceptedMessage
	if err := json.Unmarshal(body, &payload); err != nil {
		return Event{}, &DecodeError{Subject: subject, Err: fmt.Errorf("accepted event: %w", err)}
	}
	fields, err := objectFields(body)
	if err != nil {
		return Event{}, &DecodeError{Subject: subject, Err: fmt.Errorf("accepted event: %w", err)}
	}
	if err := requireFields(subject, fields, "task_id", "tenant_id", "listener_id",
		"attempt", "accepted_at_utc", "occurred_at_utc", "routing_decision", "envelope"); err != nil {
		return Event{}, err
	}
	if payload.TaskID == "" {
		return Event{}, fieldError(subject, "task_id", "a non-empty string")
	}
	if payload.TenantID == "" {
		return Event{}, fieldError(subject, "tenant_id", "a non-empty string")
	}
	if payload.ListenerID == "" {
		return Event{}, fieldError(subject, "listener_id", "a non-empty string")
	}
	if payload.Attempt == 0 {
		return Event{}, fieldError(subject, "attempt", "a positive number")
	}
	if err := validateRoutingDecision(subject, fields["routing_decision"]); err != nil {
		return Event{}, err
	}
	if err := validateEnvelope(subject, fields["envelope"]); err != nil {
		return Event{}, err
	}
	if err := validateVerdicts(subject, fields["verdicts"]); err != nil {
		return Event{}, err
	}
	for index, header := range payload.Headers {
		if header.Name == "" {
			return Event{}, fieldError(subject, fmt.Sprintf("headers[%d].name", index), "a non-empty string")
		}
	}
	for index, intent := range payload.RoutingDecision.Intents {
		if intent.Kind == "" {
			return Event{}, fieldError(subject, fmt.Sprintf("routing_decision.intents[%d].kind", index), "a non-empty string")
		}
	}
	normalizeAccepted(&payload)
	return Event{Kind: KindAccepted, Accepted: &payload}, nil
}

// decodeAttempt decodes a delivery-attempt body.
func decodeAttempt(subject string, body []byte) (Event, error) {
	var payload AttemptEvent
	if err := json.Unmarshal(body, &payload); err != nil {
		return Event{}, &DecodeError{Subject: subject, Err: fmt.Errorf("attempt event: %w", err)}
	}
	fields, err := objectFields(body)
	if err != nil {
		return Event{}, &DecodeError{Subject: subject, Err: fmt.Errorf("attempt event: %w", err)}
	}
	if err := requireFields(subject, fields, "channel", "task_id", "tenant_id", "listener_id",
		"status", "attempt", "occurred_at_utc"); err != nil {
		return Event{}, err
	}
	if payload.Channel == "" {
		return Event{}, fieldError(subject, "channel", "a non-empty string")
	}
	if payload.TaskID == "" {
		return Event{}, fieldError(subject, "task_id", "a non-empty string")
	}
	if payload.TenantID == "" {
		return Event{}, fieldError(subject, "tenant_id", "a non-empty string")
	}
	if payload.ListenerID == "" {
		return Event{}, fieldError(subject, "listener_id", "a non-empty string")
	}
	if payload.Status == "" {
		return Event{}, fieldError(subject, "status", "a non-empty string")
	}
	if payload.Attempt == 0 {
		return Event{}, fieldError(subject, "attempt", "a positive number")
	}
	return Event{Kind: KindAttempt, Attempt: &payload}, nil
}

// decodeFault decodes a routing-script fault body.
func decodeFault(subject string, body []byte) (Event, error) {
	var payload FaultEvent
	if err := json.Unmarshal(body, &payload); err != nil {
		return Event{}, &DecodeError{Subject: subject, Err: fmt.Errorf("fault event: %w", err)}
	}
	fields, err := objectFields(body)
	if err != nil {
		return Event{}, &DecodeError{Subject: subject, Err: fmt.Errorf("fault event: %w", err)}
	}
	if err := requireFields(subject, fields, "tenant_id", "listener_id", "message_ref",
		"occurred_at_utc", "script_revision_id", "script_revision", "mail_from",
		"recipient", "smtp_response", "fault", "log", "suppressed_faults"); err != nil {
		return Event{}, err
	}
	if payload.TenantID == "" {
		return Event{}, fieldError(subject, "tenant_id", "a non-empty string")
	}
	if payload.ListenerID == "" {
		return Event{}, fieldError(subject, "listener_id", "a non-empty string")
	}
	if payload.MessageRef == "" {
		return Event{}, fieldError(subject, "message_ref", "a non-empty string")
	}
	if payload.Recipient == "" {
		return Event{}, fieldError(subject, "recipient", "a non-empty string")
	}
	if err := validateFault(subject, fields["fault"]); err != nil {
		return Event{}, err
	}
	if payload.Log == nil {
		payload.Log = []string{}
	}
	return Event{Kind: KindFault, Fault: &payload}, nil
}

// validateFault checks the required nested fields of a routing fault.
func validateFault(subject string, raw json.RawMessage) error {
	fields, err := objectFields(raw)
	if err != nil {
		return &DecodeError{Subject: subject, Err: fmt.Errorf("fault: %w", err)}
	}
	return requireFields(subject, fields, "reason", "message")
}

// probeKind infers the event kind from a body whose subject is unavailable or
// unrecognized. An attempt carries a channel, and an accepted event carries a
// routing decision.
func probeKind(body []byte) Kind {
	var probe struct {
		Channel         json.RawMessage `json:"channel"`
		RoutingDecision json.RawMessage `json:"routing_decision"`
		Fault           json.RawMessage `json:"fault"`
	}
	if err := json.Unmarshal(body, &probe); err != nil {
		return ""
	}
	var channel string
	if err := json.Unmarshal(probe.Channel, &channel); err == nil && channel != "" {
		return KindAttempt
	}
	if len(probe.RoutingDecision) > 0 && string(probe.RoutingDecision) != "null" {
		return KindAccepted
	}
	if len(probe.Fault) > 0 && string(probe.Fault) != "null" {
		return KindFault
	}
	return ""
}

// validateRoutingDecision checks the required nested fields of a routing
// decision.
func validateRoutingDecision(subject string, raw json.RawMessage) error {
	fields, err := objectFields(raw)
	if err != nil {
		return &DecodeError{Subject: subject, Err: fmt.Errorf("routing_decision: %w", err)}
	}
	if err := requireFields(subject, fields, "terminal_action", "used_listener_default"); err != nil {
		return err
	}
	var decision struct {
		TerminalAction string `json:"terminal_action"`
	}
	if err := json.Unmarshal(raw, &decision); err != nil {
		return &DecodeError{Subject: subject, Err: fmt.Errorf("routing_decision: %w", err)}
	}
	if decision.TerminalAction == "" {
		return fieldError(subject, "routing_decision.terminal_action", "a non-empty string")
	}
	return nil
}

// validateEnvelope checks the required nested fields of an SMTP envelope.
func validateEnvelope(subject string, raw json.RawMessage) error {
	fields, err := objectFields(raw)
	if err != nil {
		return &DecodeError{Subject: subject, Err: fmt.Errorf("envelope: %w", err)}
	}
	return requireFields(subject, fields, "mail_from")
}

// validateVerdicts checks the required nested fields of a verdict block. The
// block is optional, but a present block must describe a complete verdict.
func validateVerdicts(subject string, raw json.RawMessage) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	fields, err := objectFields(raw)
	if err != nil {
		return &DecodeError{Subject: subject, Err: fmt.Errorf("verdicts: %w", err)}
	}
	return requireFields(subject, fields, "action", "score", "required_score",
		"is_spam", "has_malware", "is_skipped", "error")
}

// objectFields decodes a JSON object into its raw fields.
func objectFields(body []byte) (map[string]json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return nil, err
	}
	if fields == nil {
		return nil, errors.New("body is not an object")
	}
	return fields, nil
}

// requireFields reports a decode error when a required field is absent or null.
func requireFields(subject string, fields map[string]json.RawMessage, names ...string) error {
	for _, name := range names {
		value, ok := fields[name]
		if !ok || string(value) == "null" {
			return fieldError(subject, name, "present")
		}
	}
	return nil
}

// fieldError builds a decode error for one malformed field.
func fieldError(subject, field, want string) error {
	return &DecodeError{
		Subject: subject,
		Err:     fmt.Errorf("field %q must be %s", field, want),
	}
}

// normalizeAccepted replaces absent collections with empty slices so callers
// can range over them without nil checks.
func normalizeAccepted(payload *AcceptedMessage) {
	if payload.RoutingDecision.Intents == nil {
		payload.RoutingDecision.Intents = []RoutingIntent{}
	}
	if payload.RoutingDecision.Skipped == nil {
		payload.RoutingDecision.Skipped = []RoutingSkip{}
	}
	if payload.RoutingDecision.Log == nil {
		payload.RoutingDecision.Log = []string{}
	}
	if payload.Headers == nil {
		payload.Headers = []HeaderField{}
	}
	if payload.Envelope.RcptTo == nil {
		payload.Envelope.RcptTo = []string{}
	}
	if payload.Verdicts != nil && payload.Verdicts.MalwareNames == nil {
		payload.Verdicts.MalwareNames = []string{}
	}
}

// subjectKind returns the final subject token, which is the event kind.
func subjectKind(subject string) string {
	subject = strings.TrimSpace(subject)
	if i := strings.LastIndexByte(subject, '.'); i >= 0 {
		return strings.TrimSpace(subject[i+1:])
	}
	return subject
}
