package notify

import (
	"errors"
	"strings"
	"testing"
)

const (
	acceptedBody = `{
		"task_id": "task-1",
		"tenant_id": "tenant-1",
		"listener_id": "listener-1",
		"message_ref": "message-ref-1",
		"attempt": 1,
		"accepted_at_utc": 1700000000,
		"occurred_at_utc": 1700000001,
		"routing_decision": {
			"terminal_action": "TERMINAL_ACTION_TYPE_RELAY",
			"used_listener_default": false,
			"script_revision_id": "revision-3",
			"script_revision": 3,
			"intents": [
				{"kind": "header.set", "header": "X-Route", "value": "primary"},
				{"kind": "forward.smtp", "ref": "forward-1", "reason": "policy"}
			],
			"skipped": [
				{"intent": {"kind": "header.set", "header": "DKIM-Signature", "value": "x"}, "reason": "signed"}
			],
			"log": ["routed to primary"],
			"fault": {"reason": "quarantined", "message": "held", "line": 4},
			"http_calls": [
				{"endpoint": "risk", "status": 200, "duration_ms": 12, "request_bytes": 64, "response_bytes": 8, "cached": true}
			]
		},
		"verdicts": {
			"action": "add header",
			"score": 7.5,
			"required_score": 6,
			"is_spam": true,
			"has_malware": false,
			"malware_names": [],
			"is_skipped": false,
			"error": ""
		},
		"envelope": {"mail_from": "sender@example.com", "rcpt_to": ["rcpt@example.com"]},
		"message": {"subject": "hi"},
		"headers": [{"name": "Subject", "value": "hi"}],
		"raw_email": {
			"url": "https://raw.example/messages/task-1.eml",
			"token_type": "Bearer",
			"access_token": "secret-token",
			"expires_at_utc": 1700100000,
			"size_bytes": 12,
			"sha256_hex": "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824",
			"content_type": "text/plain"
		}
	}`

	smtpAttemptBody = `{
		"channel": "smtp",
		"task_id": "task-1",
		"tenant_id": "tenant-1",
		"listener_id": "listener-1",
		"message_ref": "message-ref-1",
		"correlation_id": "accepted-1",
		"status": "deferred",
		"attempt": 3,
		"accepted_at_utc": 1700000000,
		"occurred_at_utc": 1700000001,
		"source_ip": "192.0.2.1",
		"destination_domain": "example.com",
		"remote_host": "mx.example.com",
		"smtp_code": 451,
		"enhanced_status_code": "4.7.1",
		"reason": "smtp_transient",
		"remote_response": "try later",
		"next_retry_at_utc": 1700000060,
		"correlation_task_id": "corr-1"
	}`

	faultBody = `{
		"tenant_id": "tenant-1",
		"listener_id": "listener-1",
		"message_ref": "message-ref-1",
		"occurred_at_utc": 1700000001,
		"script_revision_id": "revision-3",
		"script_revision": 3,
		"mail_from": "sender@example.com",
		"recipient": "rcpt@example.com",
		"smtp_response": "451 4.3.0 temporarily unable to accept this message; try again later",
		"fault": {"reason": "runtime_error", "message": "boom", "line": 4},
		"log": ["start"],
		"http_calls": [
			{"endpoint": "risk", "status": 200, "duration_ms": 12, "request_bytes": 64, "response_bytes": 8}
		],
		"suppressed_faults": 7
	}`

	s3AttemptBody = `{
		"channel": "s3",
		"task_id": "task-1",
		"tenant_id": "tenant-1",
		"listener_id": "listener-1",
		"message_ref": "message-ref-1",
		"correlation_id": "accepted-1",
		"status": "delivered",
		"attempt": 2,
		"accepted_at_utc": 1700000000,
		"occurred_at_utc": 1700000001,
		"storage_ref": "storage-1",
		"bucket_name": "bucket",
		"object_key": "inbound/a.eml",
		"endpoint_host": "s3.example.com",
		"status_code": 200
	}`
)

func TestDecodeAccepted(t *testing.T) {
	event, err := decodeEvent("tenant.t.listener.l.events.accepted", []byte(acceptedBody))
	if err != nil {
		t.Fatalf("decodeEvent() error = %v", err)
	}
	if event.Kind != KindAccepted {
		t.Fatalf("Kind = %q, want %q", event.Kind, KindAccepted)
	}
	if event.Accepted == nil || event.Attempt != nil {
		t.Fatalf("payloads = accepted %v, attempt %v; want accepted only", event.Accepted, event.Attempt)
	}
	if got, want := event.Accepted.TaskID, "task-1"; got != want {
		t.Errorf("TaskID = %q, want %q", got, want)
	}
	if got, want := event.Accepted.RawEmail.AccessToken, "secret-token"; got != want {
		t.Errorf("RawEmail.AccessToken = %q, want %q", got, want)
	}
	decision := event.Accepted.RoutingDecision
	if got, want := decision.TerminalAction, TerminalActionRelay; got != want {
		t.Errorf("TerminalAction = %q, want %q", got, want)
	}
	if got, want := decision.ScriptRevisionID, "revision-3"; got != want {
		t.Errorf("ScriptRevisionID = %q, want %q", got, want)
	}
	if got, want := decision.ScriptRevision, int32(3); got != want {
		t.Errorf("ScriptRevision = %d, want %d", got, want)
	}
	if got, want := len(decision.Intents), 2; got != want {
		t.Fatalf("Intents = %d, want %d", got, want)
	}
	if got, want := decision.Intents[0].Kind, RoutingIntentHeaderSet; got != want {
		t.Errorf("Intents[0].Kind = %q, want %q", got, want)
	}
	if got, want := decision.Skipped[0].Reason, "signed"; got != want {
		t.Errorf("Skipped[0].Reason = %q, want %q", got, want)
	}
	if got, want := decision.Log[0], "routed to primary"; got != want {
		t.Errorf("Log[0] = %q, want %q", got, want)
	}
	if decision.Fault == nil || decision.Fault.Reason != "quarantined" {
		t.Errorf("Fault = %+v, want quarantined fault", decision.Fault)
	}
	if got, want := decision.HTTPCalls[0].Endpoint, "risk"; got != want {
		t.Errorf("HTTPCalls[0].Endpoint = %q, want %q", got, want)
	}
	if !decision.HTTPCalls[0].Cached {
		t.Error("HTTPCalls[0].Cached = false, want true")
	}
	if event.Accepted.Verdicts == nil || !event.Accepted.Verdicts.IsSpam {
		t.Errorf("Verdicts = %+v, want spam verdict", event.Accepted.Verdicts)
	}
}

func TestDecodeAcceptedWithoutOptionalCollections(t *testing.T) {
	body := `{
		"task_id": "task-1",
		"tenant_id": "tenant-1",
		"listener_id": "listener-1",
		"attempt": 1,
		"accepted_at_utc": 1700000000,
		"occurred_at_utc": 1700000001,
		"routing_decision": {"terminal_action": "TERMINAL_ACTION_TYPE_DELIVER", "used_listener_default": true},
		"envelope": {"mail_from": ""}
	}`
	event, err := decodeEvent("x.accepted", []byte(body))
	if err != nil {
		t.Fatalf("decodeEvent() error = %v", err)
	}
	if event.Accepted.RoutingDecision.Intents == nil || event.Accepted.RoutingDecision.Skipped == nil ||
		event.Accepted.RoutingDecision.Log == nil {
		t.Error("optional collections = nil, want empty slices")
	}
	if event.Accepted.Headers == nil || event.Accepted.Envelope.RcptTo == nil {
		t.Error("normalized collections = nil, want empty slices")
	}
	if event.Accepted.RawEmail.AccessToken != "" {
		t.Error("RawEmail.AccessToken is set, want empty without raw-message access")
	}
}

func TestDecodeAttemptChannels(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		channel Channel
		status  StatusOutcome
	}{
		{name: "smtp", body: smtpAttemptBody, channel: ChannelSMTP, status: StatusDeferred},
		{name: "s3", body: s3AttemptBody, channel: ChannelS3, status: StatusDelivered},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			event, err := decodeEvent("tenant.t.listener.l.events.attempt", []byte(tt.body))
			if err != nil {
				t.Fatalf("decodeEvent() error = %v", err)
			}
			if event.Kind != KindAttempt {
				t.Fatalf("Kind = %q, want %q", event.Kind, KindAttempt)
			}
			if event.Attempt == nil || event.Accepted != nil {
				t.Fatalf("payloads = accepted %v, attempt %v; want attempt only", event.Accepted, event.Attempt)
			}
			if got := event.Attempt.Channel; got != tt.channel {
				t.Errorf("Channel = %q, want %q", got, tt.channel)
			}
			if got := event.Attempt.Status; got != tt.status {
				t.Errorf("Status = %q, want %q", got, tt.status)
			}
			if got, want := event.Attempt.CorrelationID, "accepted-1"; got != want {
				t.Errorf("CorrelationID = %q, want %q", got, want)
			}
			if got, want := event.Attempt.MessageRef, "message-ref-1"; got != want {
				t.Errorf("MessageRef = %q, want %q", got, want)
			}
		})
	}
}

func TestDecodeAttemptChannelDetails(t *testing.T) {
	event, err := decodeEvent("x.events.attempt", []byte(smtpAttemptBody))
	if err != nil {
		t.Fatalf("decodeEvent() error = %v", err)
	}
	attempt := event.Attempt
	if got, want := attempt.RemoteHost, "mx.example.com"; got != want {
		t.Errorf("RemoteHost = %q, want %q", got, want)
	}
	if got, want := attempt.SMTPCode, 451; got != want {
		t.Errorf("SMTPCode = %d, want %d", got, want)
	}
	if got, want := attempt.NextRetryAtUTC, int64(1700000060); got != want {
		t.Errorf("NextRetryAtUTC = %d, want %d", got, want)
	}

	event, err = decodeEvent("x.events.attempt", []byte(s3AttemptBody))
	if err != nil {
		t.Fatalf("decodeEvent() error = %v", err)
	}
	if got, want := event.Attempt.StatusCode, 200; got != want {
		t.Errorf("StatusCode = %d, want %d", got, want)
	}
	if got, want := event.Attempt.StorageRef, "storage-1"; got != want {
		t.Errorf("StorageRef = %q, want %q", got, want)
	}
}

func TestDecodeFault(t *testing.T) {
	event, err := decodeEvent("tenant.t.listener.l.events.fault", []byte(faultBody))
	if err != nil {
		t.Fatalf("decodeEvent() error = %v", err)
	}
	if event.Kind != KindFault {
		t.Fatalf("Kind = %q, want %q", event.Kind, KindFault)
	}
	if event.Fault == nil || event.Accepted != nil || event.Attempt != nil {
		t.Fatalf("payloads = accepted %v, attempt %v, fault %v; want fault only",
			event.Accepted, event.Attempt, event.Fault)
	}
	fault := event.Fault
	if got, want := fault.MessageRef, "message-ref-1"; got != want {
		t.Errorf("MessageRef = %q, want %q", got, want)
	}
	if got, want := fault.Recipient, "rcpt@example.com"; got != want {
		t.Errorf("Recipient = %q, want %q", got, want)
	}
	if got, want := fault.ScriptRevision, int32(3); got != want {
		t.Errorf("ScriptRevision = %d, want %d", got, want)
	}
	if got, want := fault.Fault.Reason, "runtime_error"; got != want {
		t.Errorf("Fault.Reason = %q, want %q", got, want)
	}
	if got, want := fault.SuppressedFaults, uint64(7); got != want {
		t.Errorf("SuppressedFaults = %d, want %d", got, want)
	}
	if got, want := len(fault.HTTPCalls), 1; got != want {
		t.Errorf("HTTPCalls = %d, want %d", got, want)
	}
}

func TestDecodeFaultWithoutOptionalHTTPCalls(t *testing.T) {
	body := `{
		"tenant_id": "tenant-1",
		"listener_id": "listener-1",
		"message_ref": "message-ref-1",
		"occurred_at_utc": 1700000001,
		"script_revision_id": "revision-3",
		"script_revision": 3,
		"mail_from": "",
		"recipient": "rcpt@example.com",
		"smtp_response": "451 4.3.0 try again",
		"fault": {"reason": "quarantined", "message": "held"},
		"log": [],
		"suppressed_faults": 0
	}`
	event, err := decodeEvent("x.fault", []byte(body))
	if err != nil {
		t.Fatalf("decodeEvent() error = %v", err)
	}
	if event.Fault.HTTPCalls != nil {
		t.Errorf("HTTPCalls = %v, want nil", event.Fault.HTTPCalls)
	}
}

func TestDecodeIgnoresLegacyEventType(t *testing.T) {
	legacyAccepted := strings.Replace(acceptedBody, "{", `{"event_type": "inbound_email",`, 1)
	if _, err := decodeEvent("x.accepted", []byte(legacyAccepted)); err != nil {
		t.Fatalf("decodeEvent() with legacy accepted event_type error = %v", err)
	}
	legacyS3 := strings.Replace(s3AttemptBody, "{", `{"event_type": "s3_egress_status",`, 1)
	if _, err := decodeEvent("x.attempt", []byte(legacyS3)); err != nil {
		t.Fatalf("decodeEvent() with legacy s3 event_type error = %v", err)
	}
}

func TestDecodeFallsBackToBodyShape(t *testing.T) {
	for name, body := range map[string]string{
		"accepted": acceptedBody,
		"attempt":  s3AttemptBody,
		"fault":    faultBody,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := decodeEvent("", []byte(body)); err != nil {
				t.Fatalf("decodeEvent() error = %v", err)
			}
		})
	}
}

func TestDecodeRejectsMissingRequiredFields(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{
			name: "accepted without routing decision",
			body: `{"task_id":"task-1","tenant_id":"tenant-1","listener_id":"listener-1","attempt":1,"accepted_at_utc":1,"occurred_at_utc":2,"envelope":{"mail_from":""}}`,
		},
		{
			name: "accepted without terminal action",
			body: `{"task_id":"task-1","tenant_id":"tenant-1","listener_id":"listener-1","attempt":1,"accepted_at_utc":1,"occurred_at_utc":2,"routing_decision":{"used_listener_default":false},"envelope":{"mail_from":""}}`,
		},
		{
			name: "attempt without channel",
			body: `{"task_id":"task-1","tenant_id":"tenant-1","listener_id":"listener-1","status":"delivered","attempt":1,"occurred_at_utc":2}`,
		},
		{
			name: "attempt without status",
			body: `{"channel":"smtp","task_id":"task-1","tenant_id":"tenant-1","listener_id":"listener-1","attempt":1,"occurred_at_utc":2}`,
		},
		{
			name: "fault without fault",
			body: `{"tenant_id":"tenant-1","listener_id":"listener-1","message_ref":"ref","occurred_at_utc":2,"script_revision_id":"rev","script_revision":1,"mail_from":"","recipient":"r@example.com","smtp_response":"451","log":[],"suppressed_faults":0}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			subject := "x.accepted"
			switch {
			case strings.Contains(tt.name, "attempt"):
				subject = "x.attempt"
			case strings.Contains(tt.name, "fault"):
				subject = "x.fault"
			}
			_, err := decodeEvent(subject, []byte(tt.body))
			var decodeErr *DecodeError
			if !errors.As(err, &decodeErr) {
				t.Fatalf("decodeEvent() error = %v, want *DecodeError", err)
			}
		})
	}
}

func TestDecodeInvalidBody(t *testing.T) {
	_, err := decodeEvent("x.events.accepted", []byte("{"))
	var decodeErr *DecodeError
	if !errors.As(err, &decodeErr) {
		t.Fatalf("error = %v, want *DecodeError", err)
	}
	if decodeErr.Subject != "x.events.accepted" {
		t.Errorf("Subject = %q, want %q", decodeErr.Subject, "x.events.accepted")
	}
}

func TestDecodeUnrecognizedBody(t *testing.T) {
	_, err := decodeEvent("x.events.unknown", []byte(`{"foo":"bar"}`))
	var decodeErr *DecodeError
	if !errors.As(err, &decodeErr) {
		t.Fatalf("error = %v, want *DecodeError", err)
	}
}

func TestDecodeErrorMethods(t *testing.T) {
	cause := errors.New("cause")
	decodeErr := &DecodeError{Subject: "tenant.t.listener.l.events.accepted", Err: cause}
	if got := decodeErr.Error(); !strings.Contains(got, "accepted") || !strings.Contains(got, "cause") {
		t.Fatalf("Error() = %q, want subject and cause", got)
	}
	if !errors.Is(decodeErr, cause) {
		t.Fatal("errors.Is() = false, want true")
	}
}

func TestSubjectKind(t *testing.T) {
	if got, want := subjectKind("tenant.t.listener.l.events.accepted"), "accepted"; got != want {
		t.Errorf("subjectKind() = %q, want %q", got, want)
	}
	if got, want := subjectKind("  spaced.attempt  "), "attempt"; got != want {
		t.Errorf("subjectKind() = %q, want %q", got, want)
	}
	if got, want := subjectKind("noseparator"), "noseparator"; got != want {
		t.Errorf("subjectKind() = %q, want %q", got, want)
	}
}
