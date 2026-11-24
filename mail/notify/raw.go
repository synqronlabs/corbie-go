package notify

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// rawEmailTimeout is the default client timeout used when Fetch is called with
// a nil client.
const rawEmailTimeout = 60 * time.Second

// maxRawEmailBytes bounds a download when the payload does not declare a size.
const maxRawEmailBytes = 64 << 20

// Fetch downloads the raw RFC 822 message referenced by an accepted-message
// event.
//
// It sends the payload's short-lived bearer token in the Authorization header
// and verifies the downloaded bytes against the declared size and SHA-256
// digest. A nil client uses a default client with a 60-second timeout.
//
// Raw-message access is granted to MTA listeners only. On a submission
// listener's accepted event every RawEmail field is empty, and Fetch reports an
// error because there is nothing to download.
func (e RawEmail) Fetch(ctx context.Context, client *http.Client) ([]byte, error) {
	if strings.TrimSpace(e.URL) == "" {
		return nil, errors.New("notify: raw email URL is empty")
	}
	if strings.TrimSpace(e.AccessToken) == "" {
		return nil, errors.New("notify: raw email access token is empty")
	}
	if client == nil {
		client = &http.Client{Timeout: rawEmailTimeout}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, e.URL, nil)
	if err != nil {
		return nil, fmt.Errorf("notify: build raw email request: %w", err)
	}
	scheme := strings.TrimSpace(e.TokenType)
	if scheme == "" {
		scheme = "Bearer"
	}
	req.Header.Set("Authorization", scheme+" "+e.AccessToken)

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("notify: fetch raw email: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("notify: fetch raw email: unexpected status %s", resp.Status)
	}

	limit := int64(maxRawEmailBytes)
	if e.SizeBytes > 0 {
		limit = e.SizeBytes + 1
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return nil, fmt.Errorf("notify: read raw email: %w", err)
	}
	if e.SizeBytes > 0 && int64(len(body)) != e.SizeBytes {
		return nil, fmt.Errorf("notify: raw email size = %d bytes, want %d", len(body), e.SizeBytes)
	}
	if digest := strings.TrimSpace(e.SHA256Hex); digest != "" {
		sum := sha256.Sum256(body)
		if !strings.EqualFold(hex.EncodeToString(sum[:]), digest) {
			return nil, errors.New("notify: raw email SHA-256 mismatch")
		}
	}
	return body, nil
}
