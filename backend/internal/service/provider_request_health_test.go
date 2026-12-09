//go:build unit

package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
	"github.com/patrickmn/go-cache"

	"github.com/stretchr/testify/require"
)

func TestProviderHealthFailureClassification(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{name: "nil", want: false},
		{name: "client cancellation", err: context.Canceled, want: false},
		{name: "request timeout", err: context.DeadlineExceeded, want: true},
		{name: "upstream server error", err: &UpstreamFailoverError{StatusCode: 502}, want: true},
		{name: "client error", err: &UpstreamFailoverError{StatusCode: 400}, want: false},
		{name: "account capability mismatch is not an outage", err: newOpenAIResponsesToolsRequireResponsesFailoverError("gpt-6.1-sol"), want: false},
		{name: "rate limit", err: &UpstreamFailoverError{StatusCode: 429}, want: false},
		{name: "request scoped capacity", err: &UpstreamFailoverError{StatusCode: 529, RequestScopedTransient: true}, want: false},
		{name: "provider scoped error", err: &UpstreamFailoverError{StatusCode: 502, Scope: GatewayFailureScopeProvider}, want: false},
		{name: "request scoped error", err: &UpstreamFailoverError{StatusCode: 502, Scope: GatewayFailureScopeRequest}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, providerHealthFailure(tc.err))
		})
	}
}

func TestProviderHealthRecordsCommittedStreamTimeoutAfterOutput(t *testing.T) {
	recorder := &providerHealthRecordingCache{}
	health := &ProviderRequestHealthService{db: &sql.DB{}, cache: recorder, policies: cache.New(time.Minute, time.Minute)}
	health.policies.SetDefault("9", providerRuntimePolicy{Policy: DefaultProviderAccountHealthPolicy(), Generation: "g1", Since: time.Now().Add(-time.Hour)})
	ctx := context.WithValue(context.Background(), ctxkey.UserID, int64(6))
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	providerID := int64(18)
	firstTokenMs := 1200
	err := newOpenAICommittedStreamFailure(
		[]byte(`{"type":"response.failed","response":{"error":{"code":"stream_timeout","type":"server_error","message":"Upstream response stream timed out"}}}`),
		"Upstream response stream timed out",
	)

	(&OpenAIGatewayService{rateLimitService: &RateLimitService{providerHealth: health}}).ObserveProviderRequestHealth(
		ctx,
		c,
		&Account{ID: 9, ProviderID: &providerID},
		int64Ptr(27),
		"stable-session",
		time.Now(),
		&OpenAIForwardResult{Stream: true, FirstTokenMs: &firstTokenMs},
		err,
	)

	require.Len(t, recorder.events, 1)
	require.True(t, recorder.events[0].Failed)
	require.False(t, recorder.events[0].TimedOut, "post-output timeouts still count as hard failures")
	require.Equal(t, providerUserHealthKey(6), recorder.events[0].Session)
}

func TestProviderHealthRecordsGatewayQueueFullAsSessionOnlyAvoidance(t *testing.T) {
	recorder := &providerHealthRecordingCache{}
	health := &ProviderRequestHealthService{db: &sql.DB{}, cache: recorder, policies: cache.New(time.Minute, time.Minute)}
	health.policies.SetDefault("9", providerRuntimePolicy{Policy: DefaultProviderAccountHealthPolicy(), Generation: "g1", Since: time.Now().Add(-time.Hour)})
	ctx := context.WithValue(context.Background(), ctxkey.UserID, int64(6))
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	providerID := int64(18)
	firstTokenMs := 65000 // A late first token must not turn queue shedding into an account failure.
	err := newOpenAICommittedStreamFailure(
		[]byte(`{"type":"response.failed","response":{"error":{"code":"gateway_queue_full","type":"rate_limit_error","message":"Too many pending requests, please retry later"}}}`),
		"Too many pending requests, please retry later",
	)

	(&OpenAIGatewayService{rateLimitService: &RateLimitService{providerHealth: health}}).ObserveProviderRequestHealth(
		ctx,
		c,
		&Account{ID: 9, ProviderID: &providerID},
		int64Ptr(27),
		"stable-session",
		time.Now(),
		&OpenAIForwardResult{Stream: true, FirstTokenMs: &firstTokenMs},
		err,
	)

	require.Len(t, recorder.events, 1)
	require.False(t, recorder.events[0].Failed, "gateway capacity must not count against account health")
	require.True(t, recorder.events[0].AvoidSession)
	require.False(t, recorder.events[0].Degraded)
}

type providerHealthRecordingCache struct {
	events         []ProviderRequestHealthEvent
	avoidBySession map[string][]ProviderSessionAvoidance
}

func (c *providerHealthRecordingCache) ObserveProviderRequestHealth(_ context.Context, e ProviderRequestHealthEvent) error {
	c.events = append(c.events, e)
	if e.AvoidSession || e.Failed || e.TimedOut {
		if c.avoidBySession == nil {
			c.avoidBySession = make(map[string][]ProviderSessionAvoidance)
		}
		c.avoidBySession[e.Session] = append(c.avoidBySession[e.Session], ProviderSessionAvoidance{AccountID: e.AccountID, Generation: e.Generation, Token: e.RequestID})
	}
	return nil
}
func (c *providerHealthRecordingCache) ProviderSessionAvoidances(_ context.Context, session string, _ time.Time) ([]ProviderSessionAvoidance, error) {
	return c.avoidBySession[session], nil
}

func (c *providerHealthRecordingCache) ResolveProviderUserRotations(_ context.Context, user string, items []ProviderSessionAvoidance) error {
	remaining := c.avoidBySession[user][:0]
	for _, pending := range c.avoidBySession[user] {
		resolved := false
		for _, item := range items {
			if item.AccountID == pending.AccountID && item.Generation == pending.Generation && item.Token == pending.Token {
				resolved = true
			}
		}
		if !resolved {
			remaining = append(remaining, pending)
		}
	}
	c.avoidBySession[user] = remaining
	return nil
}

type providerRetryFlushRecorder struct {
	*httptest.ResponseRecorder
	onFlush func(string)
}

func (r *providerRetryFlushRecorder) Flush() {
	r.ResponseRecorder.Flush()
	r.onFlush(r.Body.String())
}

func TestOpenAIResponsesClientRetryAvoidsOverloadedAccountBeforeFailureFlush(t *testing.T) {
	const session = "codex-retry"
	const partial = "data: {\"type\":\"response.output_text.delta\",\"delta\":\"partial\"}\n\n"
	const overload = "data: {\"type\":\"error\",\"error\":{\"code\":\"server_is_overloaded\",\"message\":\"Our servers are currently overloaded.\"}}\n\n"
	const terminal = "data: {\"type\":\"response.failed\",\"response\":{\"id\":\"resp_overload\",\"error\":{\"code\":\"server_is_overloaded\",\"message\":\"Our servers are currently overloaded.\"}}}\n\n"
	for _, tc := range []struct {
		name        string
		passthrough bool
		terminal    string
	}{
		{"native", false, terminal}, {"native_bare_error", false, ""},
		{"passthrough", true, terminal}, {"passthrough_bare_error", true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resetOpenAIAdvancedSchedulerSettingCacheForTest()
			t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
			groupID, providerID := int64(38110), int64(18)
			accounts := newLegacySchedulerDecisionTestAccounts(groupID, true)
			primary := &accounts[0]
			primary.ProviderID = &providerID
			primary.Credentials = map[string]any{"api_key": "test-key"}
			primary.Extra["openai_passthrough"] = tc.passthrough
			svc := newLegacySchedulerDecisionTestService(accounts, true, schedulerTestConcurrencyCache{})
			state := &providerHealthRecordingCache{}
			health := &ProviderRequestHealthService{db: &sql.DB{}, cache: state, policies: cache.New(time.Minute, time.Minute)}
			health.policies.SetDefault(strconv.FormatInt(primary.ID, 10), providerRuntimePolicy{
				Policy: DefaultProviderAccountHealthPolicy(), Generation: "g1", Since: time.Now().Add(-time.Minute),
			})
			svc.rateLimitService = newOpenAIAdvancedSchedulerRateLimitService("true")
			svc.rateLimitService.providerHealth = health
			svc.httpUpstream = &httpUpstreamRecorder{resp: &http.Response{
				StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/event-stream"}},
				Body: io.NopCloser(strings.NewReader(partial + overload + tc.terminal)),
			}}
			newRequest := func() context.Context {
				return WithProviderRequestHealth(context.WithValue(context.Background(), ctxkey.UserID, int64(6)))
			}
			ctx := newRequest()
			selectAccount := func(ctx context.Context, session string, want int64) {
				t.Helper()
				selection, _, err := svc.SelectAccountWithScheduler(ctx, &groupID, "", session, "gpt-5.1", nil, OpenAIUpstreamTransportAny, false)
				require.NoError(t, err)
				require.NotNil(t, selection)
				releaseLegacySchedulerDecisionSelection(selection)
				require.Equal(t, want, selection.Account.ID)
			}
			require.NoError(t, svc.setStickySessionAccountID(ctx, &groupID, session, primary.ID, time.Hour))
			selectAccount(ctx, session, primary.ID)
			failureFlushed := false
			w := &providerRetryFlushRecorder{ResponseRecorder: httptest.NewRecorder(), onFlush: func(response string) {
				if failureFlushed || !strings.Contains(response, `"type":"response.failed"`) {
					return
				}
				failureFlushed = true
				selectAccount(newRequest(), session, accounts[1].ID)
			}}
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil).WithContext(ctx)
			c.Request.Header.Set("User-Agent", "codex_cli_rs/0.166.0")
			SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)
			_, err := svc.ForwardResponsesWithProviderHealth(ctx, c, primary, []byte(`{"model":"gpt-5.1","input":"hello","stream":true}`), &groupID, session, time.Now())
			require.Error(t, err)
			var failover *UpstreamFailoverError
			require.False(t, errors.As(err, &failover), "the partial response must not be replayed")
			require.True(t, failureFlushed, "forward error=%v body=%q", err, w.Body.String())
			require.Contains(t, w.Body.String(), `"code":"server_error"`)
			require.Equal(t, 1, strings.Count(w.Body.String(), `"type":"response.failed"`))
			require.Len(t, state.events, 1)
			require.True(t, state.events[0].AvoidSession)
			require.False(t, state.events[0].Failed)
			require.NoError(t, svc.setStickySessionAccountID(ctx, &groupID, "another-session", primary.ID, time.Hour))
			selectAccount(newRequest(), "another-session", accounts[1].ID)
		})
	}
}

func TestProviderHealthSchedulerIsolatesUserAcrossSessions(t *testing.T) {
	for _, advanced := range []bool{false, true} {
		t.Run("advanced="+strconv.FormatBool(advanced), func(t *testing.T) {
			resetOpenAIAdvancedSchedulerSettingCacheForTest()
			t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
			groupID, providerID := int64(18), int64(1)
			primary := &Account{ID: 9, ProviderID: &providerID, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true, Concurrency: 10, Priority: 0, GroupIDs: []int64{groupID}}
			backup := &Account{ID: 10, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true, Concurrency: 10, Priority: 5, GroupIDs: []int64{groupID}}
			cacheState := &providerHealthRecordingCache{avoidBySession: map[string][]ProviderSessionAvoidance{providerUserHealthKey(1): {{AccountID: 9, Generation: "g1"}}}}
			health := &ProviderRequestHealthService{db: &sql.DB{}, cache: cacheState, policies: cache.New(time.Minute, time.Minute)}
			health.policies.SetDefault("9", providerRuntimePolicy{Policy: DefaultProviderAccountHealthPolicy(), Generation: "g1", Since: time.Now().Add(-time.Hour)})
			rate := newOpenAIAdvancedSchedulerRateLimitService(strconv.FormatBool(advanced))
			rate.providerHealth = health
			bindingCache := &schedulerTestGatewayCache{sessionBindings: map[string]int64{"openai:slow-session": 9, "openai:normal-session": 9}}
			svc := &OpenAIGatewayService{
				accountRepo: schedulerTestOpenAIAccountRepo{accounts: []Account{*primary, *backup}},
				cache:       bindingCache, cfg: &config.Config{}, rateLimitService: rate,
				schedulerSnapshot:  &SchedulerSnapshotService{cache: &openAISnapshotCacheStub{snapshotAccounts: []*Account{primary, backup}, accountsByID: map[int64]*Account{9: primary, 10: backup}}},
				concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{}),
			}
			for _, test := range []struct {
				user    int64
				session string
				want    int64
			}{{1, "slow-session", 10}, {1, "normal-session", 10}, {1, "", 10}, {2, "slow-session", 9}} {
				ctx := WithProviderRequestHealth(context.WithValue(context.Background(), ctxkey.UserID, test.user))
				selection, _, err := svc.SelectAccountWithScheduler(ctx, &groupID, "", test.session, "gpt-5.1", nil, OpenAIUpstreamTransportAny, false)
				require.NoError(t, err)
				require.Equal(t, test.want, selection.Account.ID)
				if selection.ReleaseFunc != nil {
					selection.ReleaseFunc()
				}
				// Each user may choose the same client session string. Restore the
				// primary sticky mapping before the next independent user's request.
				bindingCache.sessionBindings["openai:slow-session"] = 9
			}
			ctx := WithProviderRequestHealth(context.WithValue(context.Background(), ctxkey.UserID, int64(1)))
			requestExclusions := map[int64]struct{}{backup.ID: {}}
			selection, _, err := svc.SelectAccountWithScheduler(ctx, &groupID, "", "normal-session", "gpt-5.1", requestExclusions, OpenAIUpstreamTransportAny, false)
			require.ErrorIs(t, err, ErrNoAvailableAccounts, "no fallback may re-admit a user-isolated account")
			require.Nil(t, selection)
			require.Equal(t, map[int64]struct{}{backup.ID: {}}, requestExclusions, "selection must preserve caller exclusions")
		})
	}
}

func TestProviderHealthUserIsolationSurvivesSessionAndGroupChanges(t *testing.T) {
	recorder := &providerHealthRecordingCache{}
	health := &ProviderRequestHealthService{db: &sql.DB{}, cache: recorder, policies: cache.New(time.Minute, time.Minute)}
	p := providerRuntimePolicy{Policy: DefaultProviderAccountHealthPolicy(), Generation: "g1", Since: time.Now().Add(-time.Hour)}
	health.policies.SetDefault("9", p)
	ctx := WithProviderRequestHealth(context.WithValue(context.Background(), ctxkey.UserID, int64(6)))
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	providerID := int64(18)
	health.Observe(ctx, c, &Account{ID: 9, ProviderID: &providerID}, 27, "first-session", time.Now(), false, true, nil, &UpstreamFailoverError{StatusCode: 503})
	for _, groupID := range []int64{27, 28} {
		for _, session := range []string{"first-session", "new-session", ""} {
			all, hard, rotations := health.selectionExclusions(ctx, groupID, session, nil, true)
			require.Contains(t, all, int64(9))
			require.NotContains(t, hard, int64(9), "pending rotation must be a relaxable exclusion")
			require.Contains(t, rotations, int64(9))
		}
	}
	other := WithProviderRequestHealth(context.WithValue(context.Background(), ctxkey.UserID, int64(7)))
	require.Empty(t, health.Exclusions(other, 27, "first-session", nil), "another user may still use this account")
	p.Generation = "g2"
	health.policies.SetDefault("9", p)
	require.Empty(t, health.Exclusions(ctx, 27, "first-session", nil), "old evidence must not fence a new policy generation")
}

func TestProviderHealthUserFailureSwitchesWithoutSameAccountRetry(t *testing.T) {
	for _, requestScoped := range []bool{false, true} {
		recorder := &providerHealthRecordingCache{}
		health := &ProviderRequestHealthService{db: &sql.DB{}, cache: recorder, policies: cache.New(time.Minute, time.Minute)}
		health.policies.SetDefault("9", providerRuntimePolicy{Policy: DefaultProviderAccountHealthPolicy(), Generation: "g1", Since: time.Now().Add(-time.Hour)})
		ctx := WithProviderRequestHealth(context.WithValue(context.Background(), ctxkey.UserID, int64(6)))
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		providerID := int64(18)
		failure := &UpstreamFailoverError{StatusCode: 503, RetryableOnSameAccount: true, RequestScopedTransient: requestScoped}
		health.Observe(ctx, c, &Account{ID: 9, ProviderID: &providerID}, 27, "", time.Now(), false, true, nil, failure)
		require.Equal(t, requestScoped, failure.RetryableOnSameAccount, "account failure switches immediately; request-only capacity retains its retry policy")
		require.NoError(t, ctx.Err(), "observing health must not cancel a paid request")
	}
}

type providerHealthBreakerSettingsRepo struct{ openAIAPIKeyHealthSettingRepo }

func (*providerHealthBreakerSettingsRepo) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{}, nil
}

func TestProviderHealthUserIsolationCannotBeBypassedByLegacyBreakerReport(t *testing.T) {
	resetOpenAIAdvancedSchedulerSettingCacheForTest()
	t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
	recorder := &providerHealthRecordingCache{}
	health := &ProviderRequestHealthService{db: &sql.DB{}, cache: recorder, policies: cache.New(time.Minute, time.Minute)}
	health.policies.SetDefault("42", providerRuntimePolicy{Policy: DefaultProviderAccountHealthPolicy(), Generation: "g1", Since: time.Now().Add(-time.Hour)})
	legacyCache := &openAIAPIKeyHealthCacheStub{tripped: true}
	repo := &openAIAPIKeyHealthAccountRepo{}
	rate := NewRateLimitService(repo, nil, &config.Config{}, nil, legacyCache)
	rate.providerHealth = health
	rate.SetSettingService(NewSettingService(&providerHealthBreakerSettingsRepo{}, &config.Config{}))
	rate.SetOpenAIAPIKeyHealthCache(legacyCache)
	svc := &OpenAIGatewayService{rateLimitService: rate}
	account := openAIHealthPoolAccount()
	providerID := int64(18)
	account.ProviderID = &providerID
	ctx, cancel := context.WithCancel(WithProviderRequestHealth(context.WithValue(context.Background(), ctxkey.UserID, int64(1))))
	cancel() // Completion reporting may run after the user disconnects.
	for i := 0; i < 10; i++ {
		require.False(t, svc.ReportOpenAIAccountScheduleResult(ctx, account, "model", false, nil, &UpstreamFailoverError{StatusCode: 502}))
	}
	require.Zero(t, legacyCache.recordCalls, "the request-count breaker cannot count failures owned by user health")
	require.Zero(t, repo.setCalls)
	account.ProviderID = nil
	require.True(t, svc.ReportOpenAIAccountScheduleResult(context.Background(), account, "model", false, nil, &UpstreamFailoverError{StatusCode: 502}), "unmanaged pool accounts retain their native breaker")
}

func TestProviderHealthSchedulerPreservesContinuationOwnership(t *testing.T) {
	for _, advanced := range []bool{false, true} {
		t.Run("advanced="+strconv.FormatBool(advanced), func(t *testing.T) {
			resetOpenAIAdvancedSchedulerSettingCacheForTest()
			t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
			groupID := int64(38110)
			const session, responseID = "failed-response-session", "resp_failed_owner"
			ctx := WithProviderRequestHealth(context.WithValue(context.Background(), ctxkey.UserID, int64(1)))
			accounts := newLegacySchedulerDecisionTestAccounts(groupID, true)
			svc := newLegacySchedulerDecisionTestService(accounts, true, schedulerTestConcurrencyCache{})
			require.NoError(t, svc.setStickySessionAccountID(ctx, &groupID, session, 38102, time.Hour))
			require.NoError(t, svc.getOpenAIWSStateStore().BindResponseAccount(ctx, groupID, responseID, 38102, time.Hour))

			avoidanceCache := &providerHealthRecordingCache{avoidBySession: map[string][]ProviderSessionAvoidance{
				providerUserHealthKey(1): {{AccountID: 38102, Generation: "g1"}},
			}}
			health := &ProviderRequestHealthService{db: &sql.DB{}, cache: avoidanceCache, policies: cache.New(time.Minute, time.Minute)}
			health.policies.SetDefault("38102", providerRuntimePolicy{Policy: DefaultProviderAccountHealthPolicy(), Generation: "g1", Since: time.Now().Add(-time.Hour)})
			svc.rateLimitService = newOpenAIAdvancedSchedulerRateLimitService(strconv.FormatBool(advanced))
			svc.rateLimitService.providerHealth = health

			selectAccount := func(canMove bool, excluded map[int64]struct{}) (*AccountSelectionResult, OpenAIAccountScheduleDecision, error) {
				selectCtx := ctx
				if !canMove {
					selectCtx = svc.WithOpenAIHTTPResponseAccount(ctx, groupID, responseID)
				}
				return svc.SelectAccountWithSchedulerForCapability(selectCtx, &groupID, responseID, session, "gpt-5.1", excluded,
					OpenAIUpstreamTransportAny, OpenAIEndpointCapabilityResponses, false, canMove, true)
			}
			selection, decision, err := selectAccount(false, nil)
			require.ErrorIs(t, err, ErrNoAvailableAccounts)
			require.Nil(t, selection, "stateful continuation cannot bypass user isolation or blindly switch accounts")

			selection, _, err = selectAccount(false, map[int64]struct{}{38102: {}})
			require.ErrorIs(t, err, ErrNoAvailableAccounts)
			require.Nil(t, selection)

			until := time.Now().Add(time.Minute)
			accounts[1].TempUnschedulableUntil = &until
			selection, _, err = selectAccount(false, nil)
			require.ErrorIs(t, err, ErrNoAvailableAccounts)
			require.Nil(t, selection)
			owner, err := svc.getOpenAIWSStateStore().GetResponseAccount(ctx, groupID, responseID)
			require.NoError(t, err)
			require.Equal(t, int64(38102), owner, "a temporary account block must preserve the continuation binding")
			accounts[1].TempUnschedulableUntil = nil

			selection, decision, err = selectAccount(true, nil)
			require.NoError(t, err)
			require.NotNil(t, selection)
			releaseLegacySchedulerDecisionSelection(selection)
			require.Equal(t, int64(38101), selection.Account.ID)
			require.False(t, decision.StickyPreviousHit)
		})
	}
}

func TestProviderHealthSchedulerRecoversUnmanagedPoolSession(t *testing.T) {
	for _, advanced := range []bool{false, true} {
		t.Run("advanced="+strconv.FormatBool(advanced), func(t *testing.T) {
			resetOpenAIAdvancedSchedulerSettingCacheForTest()
			t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
			groupID, userID := int64(38110), int64(1)
			const session = "pool-session"
			accounts := newLegacySchedulerDecisionTestAccounts(groupID, true)
			accounts[0].Credentials = map[string]any{"pool_mode": true}
			primaryID, backupID := accounts[0].ID, accounts[1].ID
			svc := newLegacySchedulerDecisionTestService(accounts, true, schedulerTestConcurrencyCache{})
			recorder := &providerHealthRecordingCache{}
			svc.rateLimitService = newOpenAIAdvancedSchedulerRateLimitService(strconv.FormatBool(advanced))
			svc.rateLimitService.providerHealth = &ProviderRequestHealthService{cache: recorder}
			newRequest := func(user int64) context.Context {
				return WithProviderRequestHealth(context.WithValue(context.Background(), ctxkey.UserID, user))
			}
			current := newRequest(userID)
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			err := newOpenAICommittedStreamReadError(errors.New("interrupted upstream"))
			var failoverErr *UpstreamFailoverError
			require.False(t, errors.As(err, &failoverErr), "committed output cannot be replayed")
			started := time.Now()
			svc.ObserveProviderRequestHealth(current, c, &accounts[0], &groupID, session, started, nil, err)
			svc.ObserveProviderRequestHealth(current, c, &accounts[0], &groupID, session, started, nil, err)
			require.Len(t, recorder.events, 1)
			require.True(t, recorder.events[0].AvoidSession)
			require.False(t, recorder.events[0].Failed)

			selectAccount := func(ctx context.Context, session string, excluded map[int64]struct{}, want int64) {
				t.Helper()
				require.NoError(t, svc.setStickySessionAccountID(ctx, &groupID, session, primaryID, time.Hour))
				selection, _, err := svc.SelectAccountWithScheduler(ctx, &groupID, "", session, "gpt-5.1", excluded, OpenAIUpstreamTransportAny, false)
				if want == 0 {
					require.ErrorIs(t, err, ErrNoAvailableAccounts)
					require.Nil(t, selection)
					return
				}
				require.NoError(t, err)
				require.NotNil(t, selection)
				releaseLegacySchedulerDecisionSelection(selection)
				require.Equal(t, want, selection.Account.ID)
			}
			selectAccount(current, session, nil, primaryID) // Existing retry policy for this request.
			selectAccount(newRequest(userID), session, nil, backupID)
			selectAccount(newRequest(userID), "another-session", nil, primaryID)
			selectAccount(newRequest(userID+1), session, nil, primaryID)
			excluded := map[int64]struct{}{backupID: {}}
			selectAccount(newRequest(userID), session, excluded, primaryID) // Only a soft-excluded candidate remains.
			require.Equal(t, map[int64]struct{}{backupID: {}}, excluded)
			excluded[primaryID] = struct{}{}
			selectAccount(newRequest(userID), session, excluded, 0)
			accounts[0].Status = StatusError
			selectAccount(newRequest(userID), session, map[int64]struct{}{backupID: {}}, 0)
		})
	}
}

type providerHealthRejectProbationCache struct{ providerHealthRecordingCache }

func (*providerHealthRejectProbationCache) AdmitProviderCacheProbation(context.Context, int64, string, string, int, time.Time) (bool, error) {
	return false, nil
}

func TestProviderHealthSessionFallbackPreservesProbation(t *testing.T) {
	resetOpenAIAdvancedSchedulerSettingCacheForTest()
	t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
	groupID := int64(38110)
	const session = "probation-session"
	accounts := newLegacySchedulerDecisionTestAccounts(groupID, true)
	primaryID, backupID := accounts[0].ID, accounts[1].ID
	svc := newLegacySchedulerDecisionTestService(accounts, true, schedulerTestConcurrencyCache{})
	observer := &providerHealthRejectProbationCache{providerHealthRecordingCache{avoidBySession: map[string][]ProviderSessionAvoidance{
		providerSessionKey(1, groupID, session): {{AccountID: primaryID, Generation: unmanagedOpenAIPoolGeneration}},
	}}}
	health := &ProviderRequestHealthService{db: &sql.DB{}, cache: observer, policies: cache.New(time.Minute, time.Minute)}
	health.policies.SetDefault("cache-probation-accounts", []providerCacheProbationAccount{{ID: primaryID, GroupID: groupID, Sessions: 2}})
	svc.rateLimitService = newOpenAIAdvancedSchedulerRateLimitService("false")
	svc.rateLimitService.providerHealth = health
	ctx := WithProviderRequestHealth(context.WithValue(context.Background(), ctxkey.UserID, int64(1)))
	selection, _, err := svc.SelectAccountWithScheduler(ctx, &groupID, "", session, "gpt-5.1", map[int64]struct{}{backupID: {}}, OpenAIUpstreamTransportAny, false)
	require.ErrorIs(t, err, ErrNoAvailableAccounts)
	require.Nil(t, selection)
}

func TestProviderHealthUsesFirstTokenNotTotalGenerationTime(t *testing.T) {
	recorder := &providerHealthRecordingCache{}
	health := &ProviderRequestHealthService{db: &sql.DB{}, cache: recorder, policies: cache.New(time.Minute, time.Minute)}
	health.policies.SetDefault("9", providerRuntimePolicy{Policy: DefaultProviderAccountHealthPolicy(), Generation: "g1", Since: time.Now().Add(-time.Hour)})
	ctx := context.WithValue(context.Background(), ctxkey.UserID, int64(1))
	providerID := int64(18)
	account := &Account{ID: 9, ProviderID: &providerID}
	for _, ttft := range []int{1000, 28000} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		result := &OpenAIForwardResult{Stream: true, FirstTokenMs: &ttft, Duration: 2 * time.Minute, UpstreamTerminalEvent: "response.completed"}
		gateway := &OpenAIGatewayService{rateLimitService: &RateLimitService{providerHealth: health}}
		gateway.ObserveProviderRequestHealth(ctx, c, account, nil, "s", time.Now(), result, nil)
	}
	require.Len(t, recorder.events, 2)
	require.False(t, recorder.events[0].Degraded)
	require.False(t, recorder.events[0].Failed)
	require.True(t, recorder.events[1].Degraded)
	require.False(t, recorder.events[1].Failed)
}
func (*providerHealthRecordingCache) ProviderRecentFailures(context.Context, int64, string, time.Time, int) (int, error) {
	return 0, nil
}
func (*providerHealthRecordingCache) ProviderRecentDegradations(context.Context, int64, string, time.Time, int) (int, error) {
	return 0, nil
}

func TestProviderHealthRecordsSlowSuccessSeparatelyFromTimeout(t *testing.T) {
	for _, tc := range []struct {
		name              string
		latency           int
		completed, stream bool
		err               error
		wantEvents        int
		failed, degraded  bool
	}{
		{"fast", 1000, true, true, nil, 1, false, false},
		{"at degraded threshold", 25000, true, true, nil, 1, false, false},
		{"slow successful stream", 28000, true, true, nil, 1, false, true},
		{"at timeout threshold", 30000, true, true, nil, 1, false, true},
		{"over timeout successful stream", 32000, true, true, nil, 1, true, false},
		{"non-stream duration", 28000, true, false, nil, 1, false, true},
		{"upstream error", 32000, false, true, &UpstreamFailoverError{StatusCode: 502}, 1, true, false},
		{"client error ignored", 32000, false, true, &UpstreamFailoverError{StatusCode: 400}, 0, false, false},
		{"cancellation ignored", 32000, false, true, context.Canceled, 0, false, false},
		{"incomplete stream ignored", 32000, false, true, nil, 0, false, false},
		{"unknown TTFT ignored", -1, true, true, nil, 0, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := &providerHealthRecordingCache{}
			s := &ProviderRequestHealthService{db: &sql.DB{}, cache: recorder, policies: cache.New(time.Minute, time.Minute)}
			s.policies.SetDefault("9", providerRuntimePolicy{Policy: DefaultProviderAccountHealthPolicy(), Generation: "g1", Since: time.Now().Add(-time.Hour)})
			ctx := context.WithValue(context.Background(), ctxkey.UserID, int64(1))
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			providerID := int64(18)
			var latency *int
			if tc.latency >= 0 {
				latency = &tc.latency
			}
			s.Observe(ctx, c, &Account{ID: 9, ProviderID: &providerID}, 5, "conversation", time.Now(), tc.completed, tc.stream, latency, tc.err)
			require.Len(t, recorder.events, tc.wantEvents)
			if tc.wantEvents > 0 {
				require.Equal(t, tc.failed, recorder.events[0].Failed)
				require.Equal(t, tc.degraded, recorder.events[0].Degraded)
			}
		})
	}
}

func TestProviderHealthClassifiesFirstResponseTimeoutForImmediateAvoidance(t *testing.T) {
	for _, tc := range []struct {
		name     string
		latency  int
		err      error
		failed   bool
		timedOut bool
	}{
		{"observed production timeout", 169477, nil, true, true},
		{"at configured timeout", 45000, nil, false, false},
		{"over configured timeout", 45001, nil, true, true},
		{"ordinary slow response", 33841, nil, false, false},
		{"fast response", 9064, nil, false, false},
		{"upstream failure is immediately attributable", -1, &UpstreamFailoverError{StatusCode: 502}, true, false},
		{"deadline before first output", -1, fmt.Errorf("upstream: %w", context.DeadlineExceeded), true, true},
		{"network timeout before first output", -1, &net.DNSError{IsTimeout: true}, true, true},
		{"timeout after timely first output", 1000, context.DeadlineExceeded, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := &providerHealthRecordingCache{}
			s := &ProviderRequestHealthService{db: &sql.DB{}, cache: recorder, policies: cache.New(time.Minute, time.Minute)}
			p := DefaultProviderAccountHealthPolicy()
			p.TimeoutMS = 45000
			s.policies.SetDefault("9", providerRuntimePolicy{Policy: p, Generation: "g1", Since: time.Now().Add(-time.Hour)})
			ctx := context.WithValue(context.Background(), ctxkey.UserID, int64(6))
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			providerID := int64(28)
			var latency *int
			if tc.latency >= 0 {
				latency = &tc.latency
			}
			s.Observe(ctx, c, &Account{ID: 9, ProviderID: &providerID}, 27, "sessionA", time.Now(), tc.err == nil, true, latency, tc.err)
			require.Len(t, recorder.events, 1)
			require.Equal(t, tc.failed, recorder.events[0].Failed)
			require.Equal(t, tc.timedOut, recorder.events[0].TimedOut)
		})
	}
}
