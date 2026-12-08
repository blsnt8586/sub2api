package sub2api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// NewAPIRefreshError preserves the upstream status and a bounded machine code.
// Never retain the message or response body: auth responses may echo secrets.
type NewAPIRefreshError struct {
	StatusCode int
	Code       string
	RetryAfter time.Duration
}

func (e *NewAPIRefreshError) Error() string {
	message := fmt.Sprintf("New API session refresh rejected: HTTP %d", e.StatusCode)
	if e.Code != "" {
		message += " (" + e.Code + ")"
	}
	return message
}

func (e *NewAPIRefreshError) Unwrap() error {
	if e.StatusCode == http.StatusUnauthorized {
		return &ErrUnauthorized{Body: "New API refresh session rejected"}
	}
	return &HTTPError{StatusCode: e.StatusCode, Body: "New API refresh session rejected"}
}

func safeNewAPIRefreshCode(body []byte) string {
	var envelope struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(body, &envelope) != nil || len(envelope.Code) == 0 || len(envelope.Code) > 64 {
		return ""
	}
	for _, c := range envelope.Code {
		if (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '_' {
			return ""
		}
	}
	return envelope.Code
}

func (n *newAPIClient) requestRefresh(ctx context.Context) (*http.Response, []byte, error) {
	// Send exactly the persisted refresh cookie. Mixing an explicit Cookie
	// header with the jar can append an older same-name cookie after rotation.
	client := *n.client.HTTPClient
	client.Jar = nil
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.client.requestURL("/api/user/auth/refresh"), nil)
		if err != nil {
			return nil, nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: "new_api_refresh", Value: n.session.RefreshCookie})
		if base, err := url.Parse(n.client.BaseURL); err == nil {
			req.Header.Set("Origin", base.Scheme+"://"+base.Host)
			req.Header.Set("Referer", base.Scheme+"://"+base.Host+"/")
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, nil, fmt.Errorf("New API session refresh failed: %w", err)
		}
		const maxBody = 1 << 20
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
		_ = resp.Body.Close()
		if readErr != nil {
			return nil, nil, readErr
		}
		if len(body) > maxBody {
			return nil, nil, fmt.Errorf("New API refresh response exceeds 1 MiB (HTTP %d)", resp.StatusCode)
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return resp, body, nil
		}
		code := safeNewAPIRefreshCode(body)
		if strings.Contains(code, n.session.Token) || strings.Contains(code, n.session.RefreshCookie) {
			code = ""
		}
		refreshErr := &NewAPIRefreshError{StatusCode: resp.StatusCode, Code: code, RetryAfter: refreshRetryAfter(resp.Header, time.Now())}
		if attempt >= 2 || resp.StatusCode != http.StatusConflict || (code != "AUTH_REFRESH_RACE" && code != "AUTH_SESSION_MISMATCH") {
			return nil, nil, refreshErr
		}
		// Match the web client's bounded recovery for a simultaneous rotation.
		// Do not retry invalid cookies, permission errors, rate limits or 5xx:
		// a refresh may already have rotated remotely even if the reply was lost.
		timer := time.NewTimer(time.Duration(attempt+1) * 350 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, nil, ctx.Err()
		case <-timer.C:
		}
	}
}
