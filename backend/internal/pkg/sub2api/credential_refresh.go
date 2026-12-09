package sub2api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// CredentialRefreshError retains only safe protocol metadata. Auth response
// bodies/messages can contain a refresh token and must never reach logs.
type CredentialRefreshError struct {
	StatusCode int
	Code       string
	RetryAfter time.Duration
}

func (e *CredentialRefreshError) Error() string {
	return fmt.Sprintf("credential refresh rejected: HTTP %d (%s)", e.StatusCode, e.Code)
}
func (e *CredentialRefreshError) Unwrap() error {
	if e.StatusCode == http.StatusUnauthorized {
		return &ErrUnauthorized{Body: "refresh rejected"}
	}
	return &HTTPError{StatusCode: e.StatusCode, Body: "refresh rejected"}
}

func safeCredentialRefreshCode(body []byte) string {
	var v struct {
		Code   json.RawMessage `json:"code"`
		Reason string          `json:"reason"`
		Error  struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &v) != nil {
		return ""
	}
	var legacyCode string
	_ = json.Unmarshal(v.Code, &legacyCode) // Standard Sub2API uses a numeric code and a string reason.
	for _, code := range []string{v.Reason, v.Error.Code, legacyCode} {
		switch code {
		case "REFRESH_TOKEN_INVALID", "REFRESH_TOKEN_EXPIRED", "REFRESH_TOKEN_REUSED", "REFRESH_TOKEN_REVOKED", "AUTH_SESSION_REVOKED", "AUTH_SESSION_EXPIRED", "AUTH_REFRESH_TOKEN_INVALID", "invalid_grant":
			return code
		}
	}
	return ""
}

func refreshRetryAfter(h http.Header, now time.Time) time.Duration {
	v := strings.TrimSpace(h.Get("Retry-After"))
	const cap = 24 * time.Hour
	if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
		if n > int64(cap/time.Second) {
			return cap
		}
		return time.Duration(n) * time.Second
	}
	if at, err := http.ParseTime(v); err == nil && at.After(now) {
		return min(at.Sub(now), cap)
	}
	return 0
}

// ConfigureCredentialRefreshPolicy covers scheduled and opportunistic refreshes,
// inside the existing singleflight owner. It does not retry a rotation itself.
func (c *Client) ConfigureCredentialRefreshPolicy(before func(context.Context) error, after func(context.Context, error)) {
	c.beforeCredentialRefresh, c.afterCredentialRefresh = before, after
}

func (c *Client) beginCredentialRefresh(ctx context.Context) error {
	if c.beforeCredentialRefresh != nil {
		return c.beforeCredentialRefresh(ctx)
	}
	return nil
}
func (c *Client) endCredentialRefresh(ctx context.Context, err error) {
	if c.afterCredentialRefresh != nil {
		c.afterCredentialRefresh(ctx, err)
	}
}
