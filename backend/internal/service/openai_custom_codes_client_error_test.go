//go:build unit

package service

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func openAIClientErrorAccountExcluding400() *Account {
	account := newOpenAIUpstreamErrorTestAccount()
	account.Type = AccountTypeAPIKey
	providerID := int64(25)
	account.ProviderID = &providerID
	account.Credentials = map[string]any{
		"custom_error_codes_enabled": true,
		"custom_error_codes":         []any{401, 403, 429, 500, 502, 503, 529},
	}
	return account
}

func TestOpenAICustomCodesPreserveDeterministic400(t *testing.T) {
	for _, body := range []string{
		// Same structured error as server-45 #37639-#37648.
		`{"error":{"code":"context_length_exceeded","message":"Your input exceeds the context window of this model. Please adjust your input and try again.","param":"input","type":"invalid_request_error"}}`,
		openAIInvalidFunctionParametersBody,
		`{"error":{"code":"invalid_value","message":"Invalid value for temperature","param":"temperature","type":"invalid_request_error"}}`,
	} {
		for _, compat := range []bool{false, true} {
			name := gjson.Get(body, "error.code").String() + "/native"
			if compat {
				name = gjson.Get(body, "error.code").String() + "/compat"
			}
			t.Run(name, func(t *testing.T) {
				c, rec := newOpenAIUpstreamErrorTestContext(t)
				repo := &errorPolicyRepoStub{}
				svc := &OpenAIGatewayService{cfg: &config.Config{}, rateLimitService: NewRateLimitService(repo, nil, &config.Config{}, nil, nil)}
				account := openAIClientErrorAccountExcluding400()
				account.Credentials["temp_unschedulable_enabled"] = true
				account.Credentials["temp_unschedulable_rules"] = []any{map[string]any{
					"scope": "account", "error_code": float64(400),
					"keywords": []any{gjson.Get(body, "error.message").String()}, "duration_minutes": float64(10),
				}}
				require.False(t, account.ShouldHandleErrorCode(http.StatusBadRequest))
				ctx := WithOpsCustomAccountErrorTracking(c.Request.Context())
				c.Request = c.Request.WithContext(ctx)
				resp := newOpenAIUpstreamErrorResponse(http.StatusBadRequest, body)
				var err error
				if compat {
					_, err = svc.handleCompatErrorResponse(resp, c, account, func(c *gin.Context, status int, typ, msg string) {
						c.JSON(status, gin.H{"error": gin.H{"type": typ, "message": msg}})
					}, "gpt-5.4")
				} else {
					_, err = svc.handleErrorResponse(ctx, resp, c, account, nil, "gpt-5.4")
				}
				require.Error(t, err)
				var failover *UpstreamFailoverError
				require.False(t, errors.As(err, &failover))
				require.Equal(t, http.StatusBadRequest, rec.Code)
				require.Equal(t, gjson.Get(body, "error.message").String(), gjson.Get(rec.Body.String(), "error.message").String())
				require.Equal(t, "invalid_request_error", gjson.Get(rec.Body.String(), "error.type").String())
				if !compat {
					for _, field := range []string{"code", "param"} {
						require.Equal(t, gjson.Get(body, "error."+field).String(), gjson.Get(rec.Body.String(), "error."+field).String())
					}
				}
				require.True(t, IsResponseCommitted(c))
				require.False(t, providerHealthFailure(err))
				require.False(t, providerHealthSessionAvoidance(err))
				require.Zero(t, repo.setErrCalls, "excluded 400 must not stop the account")
				_, _, matched := GetOpsCustomAccountError(ctx)
				require.False(t, matched)
			})
		}
	}
}

func TestOpenAICustomCodesClientErrorStillHonorsPassthroughRule(t *testing.T) {
	for _, compat := range []bool{false, true} {
		t.Run(map[bool]string{false: "native", true: "compat"}[compat], func(t *testing.T) {
			c, rec := newOpenAIUpstreamErrorTestContext(t)
			rules := &ErrorPassthroughService{}
			rules.setLocalCache([]*model.ErrorPassthroughRule{
				newNonFailoverPassthroughRule(400, "automation_update", 418, "custom client message"),
			})
			BindErrorPassthroughService(c, rules)
			svc := &OpenAIGatewayService{cfg: &config.Config{}}
			resp := newOpenAIUpstreamErrorResponse(400, openAIInvalidFunctionParametersBody)
			var err error
			if compat {
				_, err = svc.handleCompatErrorResponse(resp, c, openAIClientErrorAccountExcluding400(), func(c *gin.Context, status int, typ, msg string) {
					c.JSON(status, gin.H{"error": gin.H{"type": typ, "message": msg}})
				})
			} else {
				_, err = svc.handleErrorResponse(context.Background(), resp, c, openAIClientErrorAccountExcluding400(), nil)
			}
			require.Error(t, err)
			require.Equal(t, 418, rec.Code)
			require.Equal(t, "custom client message", gjson.Get(rec.Body.String(), "error.message").String())
		})
	}
}

func TestOpenAICustomCodesForwardKeeps400Classification(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		failover   bool
		cyber      bool
	}{
		{"context", `{"error":{"code":"context_length_exceeded","type":"invalid_request_error","param":"input","message":"Your input exceeds the context window of this model."}}`, false, false},
		{"schema", openAIInvalidFunctionParametersBody, false, false},
		{"capacity", `{"error":{"type":"invalid_request_error","message":"Selected model is at capacity. Please try a different model."}}`, true, false},
		{"cyber", `{"error":{"code":"cyber_policy","type":"invalid_request_error","message":"Request blocked by cyber policy"}}`, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, rec := newOpenAIUpstreamErrorTestContext(t)
			account := openAIClientErrorAccountExcluding400()
			account.Credentials["api_key"] = "test-key"
			svc := &OpenAIGatewayService{
				cfg: &config.Config{},
				httpUpstream: &httpUpstreamRecorder{
					resp: newOpenAIUpstreamErrorResponse(http.StatusBadRequest, tc.body),
				},
			}
			_, err := svc.Forward(c.Request.Context(), c, account, []byte(`{"model":"gpt-5.4","stream":false,"input":"hello"}`))
			require.Error(t, err)
			var failover *UpstreamFailoverError
			require.Equal(t, tc.failover, errors.As(err, &failover))
			if tc.failover {
				require.False(t, c.Writer.Written())
				require.Equal(t, http.StatusBadRequest, failover.StatusCode)
			} else {
				require.Equal(t, http.StatusBadRequest, rec.Code)
				require.Equal(t, gjson.Get(tc.body, "error.code").String(), gjson.Get(rec.Body.String(), "error.code").String())
			}
			require.Equal(t, tc.cyber, GetOpsCyberPolicy(c) != nil)
		})
	}
}
