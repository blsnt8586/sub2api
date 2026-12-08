package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	coderws "github.com/coder/websocket"
	"github.com/tidwall/gjson"
)

const ProviderAccountTurnReselectReason GatewayFailureReason = "provider_turn_reselect"

type providerAccountTurnAdmissionError struct{ reason string }

func (e *providerAccountTurnAdmissionError) Error() string { return e.reason }

func NewProviderAccountTurnAdmissionError(reason string) error {
	return NewOpenAIWSClientCloseError(coderws.StatusTryAgainLater, "account is no longer eligible for this connection, please reconnect", &providerAccountTurnAdmissionError{reason: reason})
}

func ProviderOpenAIHasObservedUsage(ctx context.Context, account *Account, result *OpenAIForwardResult) bool {
	return result != nil && UsesProviderAccountFailover(ctx, account) && (openAIUsageHasTokens(&result.Usage) || result.ImageCount > 0 || result.SearchCount > 0)
}

// UsesProviderAccountFailover keeps provider recovery inside the current request.
// The exclusion set, rather than a fixed switch count, bounds the finite walk.
// Once a provider account participates, the same rule applies to its alternates.
func UsesProviderAccountFailover(ctx context.Context, account *Account) bool {
	tracking := providerHealthTracking(ctx)
	if account != nil && account.ProviderID != nil && *account.ProviderID > 0 {
		if tracking != nil {
			tracking.providerFailover.Store(true)
		}
		return true
	}
	return tracking != nil && tracking.providerFailover.Load()
}

// CheckProviderAccountTurnAdmission checks only at the next request boundary.
// The in-flight response is never cancelled by passive health changes.
func (s *OpenAIGatewayService) CheckProviderAccountTurnAdmission(ctx context.Context, account *Account, groupID *int64, session string) error {
	if account == nil || account.ProviderID == nil {
		return nil
	}
	if s.accountRepo == nil {
		return fmt.Errorf("account admission repository unavailable")
	}
	latest, err := s.accountRepo.GetByID(ctx, account.ID)
	if err != nil {
		return fmt.Errorf("account admission unavailable: %w", err)
	}
	if latest == nil || !latest.IsSchedulable() || providerHealthAccountBinding(latest) != providerHealthAccountBinding(account) {
		return &providerAccountTurnAdmissionError{reason: "account is no longer eligible"}
	}
	if !s.openAIAccountMatchesSchedulingGroup(latest, groupID) {
		return &providerAccountTurnAdmissionError{reason: "account no longer belongs to the request group"}
	}
	if s.rateLimitService != nil && s.rateLimitService.providerHealth != nil {
		exclusions := s.rateLimitService.providerHealth.Exclusions(ctx, derefGroupID(groupID), session, nil)
		if _, blocked := exclusions[account.ID]; blocked {
			return &providerAccountTurnAdmissionError{reason: "account is temporarily avoided for this user"}
		}
	}
	return nil
}

// Only account-admission failures can request migration here. Billing, security
// and policy hook errors retain their original outcome. An opaque external
// continuation or incomplete tool history must reconnect on its owning account.
func providerWSAdmissionRetry(err error, payload []byte, history []json.RawMessage, historyExists, historyComplete bool, lastResponseID, originalModel, initialModel string) error {
	var admission *providerAccountTurnAdmissionError
	if !errors.As(err, &admission) || (initialModel != "" && originalModel != initialModel) {
		return err
	}
	previous := strings.TrimSpace(gjson.GetBytes(payload, "previous_response_id").String())
	if previous != "" && (!historyComplete || lastResponseID == "" || previous != lastResponseID) {
		return err
	}
	coverage := AnalyzeToolCallOutputContextCoverageBytes(payload)
	input, exists, buildErr := buildOpenAIWSReplayInputSequence(history, historyExists, payload, previous != "" || (coverage.HasFunctionCallOutput && !coverage.ContextCoversAllCallIDs))
	if buildErr != nil {
		return err
	}
	retry, safe, buildErr := buildOpenAIWSCurrentTurnRetryPayload(payload, input, exists, originalModel)
	if buildErr != nil || !safe {
		return err
	}
	return newOpenAIWSCurrentTurnFailoverError(&UpstreamFailoverError{
		StatusCode: http.StatusServiceUnavailable, Scope: GatewayFailureScopeRequest,
		Reason: ProviderAccountTurnReselectReason,
	}, retry)
}
