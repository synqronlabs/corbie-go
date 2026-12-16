package mail_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/synqronlabs/corbie-go/v2/mail"
)

func TestNewHTTPValidation(t *testing.T) {
	tests := []struct {
		name    string
		opts    []mail.Option
		wantErr bool
	}{
		{
			name: "base URL",
			opts: []mail.Option{
				mail.WithBaseURL("https://smtp.example.com"),
				mail.WithCredentials("crb_tx_ab12cd34ef56", "secret"),
			},
		},
		{
			name: "address",
			opts: []mail.Option{
				mail.WithAddress("smtp.example.com", 443),
				mail.WithCredentials("crb_tx_ab12cd34ef56", "secret"),
			},
		},
		{
			name:    "missing endpoint",
			opts:    []mail.Option{mail.WithCredentials("user", "secret")},
			wantErr: true,
		},
		{
			name:    "missing credentials",
			opts:    []mail.Option{mail.WithBaseURL("https://smtp.example.com")},
			wantErr: true,
		},
		{
			name: "empty username",
			opts: []mail.Option{
				mail.WithBaseURL("https://smtp.example.com"),
				mail.WithCredentials("", "secret"),
			},
			wantErr: true,
		},
		{
			name: "empty secret",
			opts: []mail.Option{
				mail.WithBaseURL("https://smtp.example.com"),
				mail.WithCredentials("user", ""),
			},
			wantErr: true,
		},
		{
			name: "bad scheme",
			opts: []mail.Option{
				mail.WithBaseURL("ftp://smtp.example.com"),
				mail.WithCredentials("user", "secret"),
			},
			wantErr: true,
		},
		{
			name: "nil HTTP client",
			opts: []mail.Option{
				mail.WithBaseURL("https://smtp.example.com"),
				mail.WithCredentials("user", "secret"),
				mail.WithHTTPClient(nil),
			},
			wantErr: true,
		},
		{
			name: "both address and base URL",
			opts: []mail.Option{
				mail.WithAddress("smtp.example.com", 587),
				mail.WithBaseURL("https://smtp.example.com"),
				mail.WithCredentials("user", "secret"),
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, err := mail.NewHTTP(tt.opts...)
			if tt.wantErr {
				if err == nil {
					t.Fatal("NewHTTP() error = nil, want error")
				}
				return
			}
			if err != nil {
				t.Fatalf("NewHTTP() error = %v", err)
			}
			if err := client.Close(); err != nil {
				t.Errorf("Close() error = %v", err)
			}
		})
	}
}

func TestNewSelectsHTTPWithBaseURL(t *testing.T) {
	client, err := mail.New(
		mail.WithBaseURL("https://smtp.example.com"),
		mail.WithCredentials("user", "secret"),
	)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if client == nil {
		t.Fatal("New() client = nil")
	}
}

func TestHTTPSendMessage(t *testing.T) {
	const (
		username = "crb_tx_ab12cd34ef56"
		secret   = "supersecret"
		ref      = "0194f3a2-5c1d-7e00-8a11-2b3c4d5e6f70"
	)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if got, want := r.Method, http.MethodPost; got != want {
			t.Errorf("method = %q, want %q", got, want)
		}
		if got, want := r.URL.Path, "/v1/messages"; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		if got, want := r.URL.Query().Get("from"), "sender@example.com"; got != want {
			t.Errorf("from = %q, want %q", got, want)
		}
		if got, want := r.URL.Query()["to"], []string{"a@example.com", "b@example.com"}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
			t.Errorf("to = %v, want %v", got, want)
		}
		if got, want := r.Header.Get("Content-Type"), "message/rfc822"; got != want {
			t.Errorf("Content-Type = %q, want %q", got, want)
		}
		user, pass, ok := r.BasicAuth()
		if !ok || user != username || pass != secret {
			t.Errorf("basic auth = %q/%q/%v", user, pass, ok)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		for _, want := range []string{"From: sender@example.com", "Subject: Hello", "hello body"} {
			if !strings.Contains(string(body), want) {
				t.Errorf("body missing %q:\n%s", want, body)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, `{"message_ref":"`+ref+`"}`)
	}))
	defer server.Close()

	client, err := mail.NewHTTP(
		mail.WithBaseURL(server.URL),
		mail.WithCredentials(username, secret),
	)
	if err != nil {
		t.Fatalf("NewHTTP() error = %v", err)
	}
	defer func() {
		if err := client.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	}()

	result, err := client.Send(context.Background(), mail.NewMessage().
		From("sender@example.com").
		To("a@example.com").
		Bcc("b@example.com").
		Subject("Hello").
		Text("hello body"))
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if result.MessageRef != ref {
		t.Errorf("MessageRef = %q, want %q", result.MessageRef, ref)
	}
	if result.Code != http.StatusAccepted {
		t.Errorf("Code = %d, want %d", result.Code, http.StatusAccepted)
	}
	if calls.Load() != 1 {
		t.Errorf("requests = %d, want 1", calls.Load())
	}
}

func TestHTTPNullSenderAndSendRaw(t *testing.T) {
	const raw = "From: sender@example.com\r\nTo: recipient@example.com\r\n\r\nbody\r\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			t.Fatalf("parse query: %v", err)
		}
		if values, ok := query["from"]; !ok || len(values) != 1 || values[0] != "" {
			t.Errorf("from = %v, want one empty value", values)
		}
		if got := query["to"]; len(got) != 1 || got[0] != "recipient@example.com" {
			t.Errorf("to = %v", got)
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != raw {
			t.Errorf("body = %q, want raw message", body)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = io.WriteString(w, `{"message_ref":"ref-1"}`)
	}))
	defer server.Close()

	client, err := mail.NewHTTP(
		mail.WithBaseURL(server.URL+"/"),
		mail.WithCredentials("user", "secret"),
	)
	if err != nil {
		t.Fatalf("NewHTTP() error = %v", err)
	}
	result, err := client.SendRaw(context.Background(), mail.Envelope{
		To: []string{"recipient@example.com"},
	}, strings.NewReader(raw))
	if err != nil {
		t.Fatalf("SendRaw() error = %v", err)
	}
	if result.MessageRef != "ref-1" {
		t.Errorf("MessageRef = %q, want ref-1", result.MessageRef)
	}
}

func TestHTTPErrorMapping(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After", "60")
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"code":"not_permitted","detail":"sender domain is not granted","smtp":{"code":550,"enhanced_code":"5.7.1","message":"sender domain is not granted"}}`)
	}))
	defer server.Close()

	client, err := mail.NewHTTP(
		mail.WithBaseURL(server.URL),
		mail.WithCredentials("user", "secret"),
	)
	if err != nil {
		t.Fatalf("NewHTTP() error = %v", err)
	}
	_, err = client.Send(context.Background(), mail.NewMessage().
		From("sender@example.com").
		To("recipient@example.com").
		Subject("Hello").
		Text("body"))
	if err == nil {
		t.Fatal("Send() error = nil, want error")
	}
	var httpErr *mail.HTTPError
	if !errors.As(err, &httpErr) {
		t.Fatalf("error = %T, want *mail.HTTPError", err)
	}
	if httpErr.StatusCode != http.StatusForbidden || httpErr.Code != "not_permitted" {
		t.Errorf("HTTP error = %+v", httpErr)
	}
	if httpErr.RetryAfter != time.Minute {
		t.Errorf("RetryAfter = %v, want 1m", httpErr.RetryAfter)
	}
	if !httpErr.Permanent() || httpErr.Retryable() {
		t.Errorf("classification: permanent=%v retryable=%v", httpErr.Permanent(), httpErr.Retryable())
	}
	var smtpErr *mail.SMTPError
	if !errors.As(err, &smtpErr) {
		t.Fatalf("error = %T, want wrapped *mail.SMTPError", err)
	}
	if smtpErr.Code != 550 || smtpErr.EnhancedCode != "5.7.1" {
		t.Errorf("SMTP error = %+v", smtpErr)
	}
}

func TestHTTPRateLimitIsRetryable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"code":"rate_limited","detail":"slow down"}`)
	}))
	defer server.Close()

	client, err := mail.NewHTTP(
		mail.WithBaseURL(server.URL),
		mail.WithCredentials("user", "secret"),
	)
	if err != nil {
		t.Fatalf("NewHTTP() error = %v", err)
	}
	_, err = client.SendRaw(context.Background(), mail.Envelope{
		From: "sender@example.com",
		To:   []string{"recipient@example.com"},
	}, strings.NewReader("message"))
	var httpErr *mail.HTTPError
	if !errors.As(err, &httpErr) {
		t.Fatalf("error = %T, want *mail.HTTPError", err)
	}
	if !httpErr.Retryable() || httpErr.Permanent() {
		t.Errorf("classification: permanent=%v retryable=%v", httpErr.Permanent(), httpErr.Retryable())
	}
}

func TestHTTPRejectsSMTPOnlyEnvelopeExtensions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("server should not be called")
	}))
	defer server.Close()
	client, err := mail.NewHTTP(
		mail.WithBaseURL(server.URL),
		mail.WithCredentials("user", "secret"),
	)
	if err != nil {
		t.Fatalf("NewHTTP() error = %v", err)
	}
	if _, err := client.SendRaw(context.Background(), mail.Envelope{
		From:       "sender@example.com",
		To:         []string{"recipient@example.com"},
		RequireTLS: true,
	}, strings.NewReader("message")); err == nil {
		t.Fatal("SendRaw(RequireTLS) error = nil, want error")
	}
	if _, err := client.Send(context.Background(), mail.NewMessage().
		From("sender@example.com").
		To("recipient@example.com").
		RequireTLS().
		Text("body")); err == nil {
		t.Fatal("Send(RequireTLS) error = nil, want error")
	}
}
