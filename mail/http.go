package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	ravenmail "github.com/synqronlabs/raven/mail"
)

const (
	// httpSubmissionPath is the HTTPS submission endpoint path.
	httpSubmissionPath = "/v1/messages"
	// defaultHTTPSubmissionTimeout bounds one HTTPS submission. The server
	// accepts an upload for up to ten minutes, so the client allows a little
	// longer for the response.
	defaultHTTPSubmissionTimeout = 11 * time.Minute
	// maxHTTPResponseBody bounds how much of a submission response is read.
	maxHTTPResponseBody = 1 << 20
)

// newHTTPClient constructs a client backed by the HTTPS submission transport.
func newHTTPClient(cfg config) (*Client, error) {
	if strings.TrimSpace(cfg.baseURL) != "" && strings.TrimSpace(cfg.host) != "" {
		return nil, errors.New("mail: use either WithAddress or WithBaseURL, not both")
	}
	if err := validateCredentials(cfg); err != nil {
		return nil, err
	}
	endpoint, err := httpSubmissionEndpoint(cfg)
	if err != nil {
		return nil, err
	}
	httpClient := cfg.httpClient
	if httpClient == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		if cfg.tlsConfig != nil {
			transport.TLSClientConfig = cfg.tlsConfig
		}
		httpClient = &http.Client{
			Timeout:   defaultHTTPSubmissionTimeout,
			Transport: transport,
		}
	}
	return &Client{
		http: &httpSubmission{
			endpoint: endpoint,
			username: cfg.username,
			secret:   cfg.secret,
			client:   httpClient,
		},
	}, nil
}

// httpSubmissionEndpoint resolves the configured base address to the messages
// endpoint.
func httpSubmissionEndpoint(cfg config) (string, error) {
	base := strings.TrimSpace(cfg.baseURL)
	if base == "" {
		host := strings.TrimSpace(cfg.host)
		if host == "" {
			return "", errors.New("mail: HTTP submission base URL is required (use WithBaseURL or WithAddress)")
		}
		if strings.Contains(host, "://") {
			return "", fmt.Errorf("mail: invalid HTTP submission host %q", host)
		}
		port := cfg.port
		if !cfg.portSet {
			port = 443
		}
		if port <= 0 || port > 65535 {
			return "", fmt.Errorf("mail: invalid server port %d", port)
		}
		authority := host
		if port != 443 {
			authority = net.JoinHostPort(host, strconv.Itoa(port))
		} else if strings.Contains(host, ":") {
			authority = net.JoinHostPort(host, strconv.Itoa(port))
		}
		base = "https://" + authority
	}

	parsed, err := url.Parse(base)
	if err != nil {
		return "", fmt.Errorf("mail: parse HTTP submission base URL: %w", err)
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return "", fmt.Errorf("mail: HTTP submission base URL must use http or https, got %q", parsed.Scheme)
	}
	if parsed.Host == "" {
		return "", errors.New("mail: HTTP submission base URL must include a host")
	}
	path := strings.TrimRight(parsed.Path, "/")
	if !strings.HasSuffix(path, httpSubmissionPath) {
		path += httpSubmissionPath
	}
	parsed.Path = path
	parsed.RawPath = ""
	return parsed.String(), nil
}

// httpSubmission submits raw RFC 5322 messages over the Corbie HTTPS
// submission endpoint.
type httpSubmission struct {
	endpoint string
	username string
	secret   string
	client   *http.Client
}

// sendMessage serializes msg and submits it as one HTTPS submission.
func (h *httpSubmission) sendMessage(ctx context.Context, msg *Message) (*Result, error) {
	built, err := msg.build()
	if err != nil {
		return nil, err
	}
	if err := rejectUnsupportedHTTPEnvelope(built.Envelope); err != nil {
		return nil, err
	}
	headers := built.Content.Headers.ToRaw()
	bodyLen := int64(len(headers) + 2 + len(built.Content.Body))
	body := io.MultiReader(
		bytes.NewReader(headers),
		strings.NewReader("\r\n"),
		bytes.NewReader(built.Content.Body),
	)
	return h.submit(ctx, built.Envelope, body, bodyLen)
}

// sendRaw submits an already serialized RFC 5322 message with an explicit
// envelope.
func (h *httpSubmission) sendRaw(ctx context.Context, envelope Envelope, data io.Reader) (*Result, error) {
	if envelope.RequireTLS || envelope.DeliveryBy != nil {
		return nil, errors.New("mail: HTTP submission does not support DELIVERBY or REQUIRETLS")
	}
	ravenEnvelope, err := envelope.raven()
	if err != nil {
		return nil, err
	}
	return h.submit(ctx, ravenEnvelope, data, readerLength(data))
}

// rejectUnsupportedHTTPEnvelope refuses SMTP-only envelope extensions on the
// HTTP transport instead of silently dropping them.
func rejectUnsupportedHTTPEnvelope(envelope ravenmail.Envelope) error {
	if envelope.RequireTLS || envelope.DeliveryBy != nil {
		return errors.New("mail: HTTP submission does not support DELIVERBY or REQUIRETLS")
	}
	return nil
}

// submit sends one message and maps the endpoint's response.
func (h *httpSubmission) submit(ctx context.Context, envelope ravenmail.Envelope, body io.Reader, bodyLen int64) (*Result, error) {
	if len(envelope.To) == 0 {
		return nil, errors.New("mail: envelope requires at least one recipient")
	}
	target, err := url.Parse(h.endpoint)
	if err != nil {
		return nil, fmt.Errorf("mail: parse HTTP submission endpoint: %w", err)
	}
	query := target.Query()
	from := ""
	if !envelope.From.IsNull() {
		from = envelope.From.Mailbox.String()
	}
	query.Set("from", from)
	for _, recipient := range envelope.To {
		query.Add("to", recipient.Address.Mailbox.String())
	}
	target.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.String(), io.NopCloser(body))
	if err != nil {
		return nil, fmt.Errorf("mail: build HTTP submission request: %w", err)
	}
	if bodyLen >= 0 {
		req.ContentLength = bodyLen
	} else {
		req.ContentLength = -1
	}
	req.Header.Set("Content-Type", "message/rfc822")
	req.Header.Set("Accept", "application/json")
	req.SetBasicAuth(h.username, h.secret)

	resp, err := h.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("mail: submit over HTTPS: %w", err)
	}
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, maxHTTPResponseBody+1))
	closeErr := resp.Body.Close()
	if readErr != nil {
		return nil, fmt.Errorf("mail: read HTTP submission response: %w", readErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("mail: close HTTP submission response: %w", closeErr)
	}
	if int64(len(raw)) > maxHTTPResponseBody {
		return nil, fmt.Errorf("mail: HTTP submission response exceeds %d bytes", maxHTTPResponseBody)
	}

	if resp.StatusCode == http.StatusAccepted {
		var accepted struct {
			MessageRef string `json:"message_ref"`
		}
		if len(bytes.TrimSpace(raw)) > 0 {
			if err := json.Unmarshal(raw, &accepted); err != nil {
				return nil, fmt.Errorf("mail: decode HTTP submission response: %w", err)
			}
		}
		return &Result{
			MessageRef: accepted.MessageRef,
			Code:       resp.StatusCode,
			Message:    strings.TrimSpace(resp.Status),
		}, nil
	}
	return nil, newHTTPSubmissionError(resp, raw, time.Now())
}

// readerLength reports the remaining length of r when it is cheaply known,
// or -1 otherwise.
func readerLength(r io.Reader) int64 {
	if sized, ok := r.(interface{ Len() int }); ok {
		return int64(sized.Len())
	}
	return -1
}
