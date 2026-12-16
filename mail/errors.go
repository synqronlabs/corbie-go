package mail

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	ravenclient "github.com/synqronlabs/raven/client"
)

// SMTPError reports an SMTP reply that rejected a submission.
//
// It is returned when the server refuses a command, for example when the
// sender domain is not authorized or a recipient is rejected. Inspect Code or
// the enhanced status code to make a delivery decision; Message is intended
// for humans and is not stable.
type SMTPError struct {
	// Code is the three-digit SMTP reply code.
	Code int
	// EnhancedCode is the RFC 3463 enhanced status code, when the server
	// supplied one.
	EnhancedCode string
	// Message is the server's human-readable reply text.
	Message string
}

// Error implements the error interface.
func (e *SMTPError) Error() string {
	if e.EnhancedCode != "" {
		return fmt.Sprintf("mail: smtp %d %s: %s", e.Code, e.EnhancedCode, e.Message)
	}
	return fmt.Sprintf("mail: smtp %d: %s", e.Code, e.Message)
}

// Permanent reports whether the failure is permanent (5xx). Retrying the same
// message is unlikely to succeed.
func (e *SMTPError) Permanent() bool {
	return e.Code >= 500 && e.Code < 600
}

// Transient reports whether the failure is transient (4xx). The message may be
// retried later.
func (e *SMTPError) Transient() bool {
	return e.Code >= 400 && e.Code < 500
}

// ErrDeliveryByUnsupported reports that the submission server does not
// advertise the DELIVERBY extension, so a requested delivery deadline (RFC
// 2852) cannot be honored.
var ErrDeliveryByUnsupported = errors.New("mail: server does not support DELIVERBY")

// HTTPError reports a refusal from the HTTPS submission endpoint.
//
// Code is the stable problem code from the response body, such as
// "not_permitted", "rate_limited", or "message_too_large". Detail is the
// human-readable message and is not stable. When the endpoint's mail server
// made the decision, SMTP carries its reply and is also returned by Unwrap, so
// errors.As can extract an *SMTPError as well.
type HTTPError struct {
	// StatusCode is the HTTP response status.
	StatusCode int
	// Code is the stable machine-readable problem code.
	Code string
	// Detail is the safe human-readable explanation, when provided.
	Detail string
	// RetryAfter is the server-requested delay before retrying, when present.
	RetryAfter time.Duration
	// SMTP is the underlying SMTP refusal, when the mail server made the
	// decision.
	SMTP *SMTPError
}

// SubmissionError is an alias for [HTTPError].
type SubmissionError = HTTPError

// Error implements the error interface.
func (e *HTTPError) Error() string {
	message := "mail: HTTP submission"
	if e.StatusCode != 0 {
		message += " " + strconv.Itoa(e.StatusCode)
	}
	if e.Code != "" {
		message += " " + e.Code
	}
	if e.Detail != "" {
		message += ": " + e.Detail
	} else if e.SMTP != nil && e.SMTP.Message != "" {
		message += ": " + e.SMTP.Message
	}
	return message
}

// Retryable reports whether the request may succeed if retried later. Rate
// limits (429) and server-side failures (5xx) are retryable.
func (e *HTTPError) Retryable() bool {
	return e.StatusCode == http.StatusTooManyRequests || e.StatusCode >= 500
}

// Permanent reports whether the refusal is permanent. Retrying the same
// request will not succeed without fixing the request or sender identity.
func (e *HTTPError) Permanent() bool {
	if e.SMTP != nil {
		return e.SMTP.Permanent()
	}
	return e.StatusCode >= 400 && e.StatusCode < 500 && e.StatusCode != http.StatusTooManyRequests
}

// Unwrap returns the underlying SMTP refusal, when the server supplied one.
func (e *HTTPError) Unwrap() error {
	if e.SMTP != nil {
		return e.SMTP
	}
	return nil
}

// newHTTPSubmissionError decodes a refusal from the HTTPS submission endpoint.
func newHTTPSubmissionError(resp *http.Response, raw []byte, now time.Time) *HTTPError {
	var body struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
		Error  string `json:"error"`
		SMTP   *struct {
			Code         int    `json:"code"`
			EnhancedCode string `json:"enhanced_code"`
			Message      string `json:"message"`
		} `json:"smtp"`
	}
	_ = json.Unmarshal(raw, &body)
	if body.Code == "" && body.Detail == "" && body.Error == "" && body.SMTP == nil {
		body.Detail = strings.TrimSpace(resp.Status)
	}
	httpErr := &HTTPError{
		StatusCode: resp.StatusCode,
		Code:       strings.TrimSpace(body.Code),
		Detail:     strings.TrimSpace(body.Detail),
		RetryAfter: parseHTTPRetryAfter(resp.Header.Get("Retry-After"), now),
	}
	if httpErr.Detail == "" {
		httpErr.Detail = strings.TrimSpace(body.Error)
	}
	if body.SMTP != nil {
		httpErr.SMTP = &SMTPError{
			Code:         body.SMTP.Code,
			EnhancedCode: body.SMTP.EnhancedCode,
			Message:      body.SMTP.Message,
		}
	}
	if httpErr.Detail == "" && httpErr.SMTP == nil {
		httpErr.Detail = strings.TrimSpace(resp.Status)
	}
	return httpErr
}

// parseHTTPRetryAfter reads Retry-After as delta seconds or an HTTP date.
func parseHTTPRetryAfter(value string, now time.Time) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		if seconds <= 0 {
			return 0
		}
		return time.Duration(seconds) * time.Second
	}
	if at, err := http.ParseTime(value); err == nil {
		if delay := at.Sub(now); delay > 0 {
			return delay
		}
	}
	return 0
}

// translateSMTPError converts a raven SMTP error into an [SMTPError] so callers
// do not depend on the raven package. Other errors are returned unchanged.
func translateSMTPError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ravenclient.ErrDeliveryByNotSupported) {
		return ErrDeliveryByUnsupported
	}
	var smtpErr *ravenclient.SMTPError
	if errors.As(err, &smtpErr) {
		return &SMTPError{
			Code:         smtpErr.Code,
			EnhancedCode: smtpErr.EnhancedCode,
			Message:      smtpErr.Message,
		}
	}
	return err
}
