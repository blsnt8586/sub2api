package service

import "context"

// Canvas tasks are owned by their creating account. A task lookup must never
// fall back to a different account when its sticky owner is busy/unavailable.
func (s *OpenAIGatewayService) SelectCanvasTaskAccount(ctx context.Context, groupID *int64, session, model string, excluded map[int64]struct{}, create bool) (*AccountSelectionResult, OpenAIAccountScheduleDecision, error) {
	if create {
		return s.SelectAccountWithSchedulerForCapability(ctx, groupID, "", session, model, excluded,
			OpenAIUpstreamTransportHTTPSSE, "", false, false, false, PlatformCanvas)
	}
	decision := OpenAIAccountScheduleDecision{}
	if s == nil || s.cache == nil || session == "" {
		return nil, decision, ErrNoAvailableAccounts
	}
	id, err := s.cache.GetSessionAccountID(ctx, derefGroupID(groupID), session)
	if err != nil || id <= 0 {
		return nil, decision, ErrNoAvailableAccounts
	}
	account, err := s.getSchedulableAccount(ctx, id)
	if err != nil || account == nil || account.Platform != PlatformCanvas || !account.IsSchedulable() || !s.openAIAccountMatchesSchedulingGroup(account, groupID) {
		return nil, decision, ErrNoAvailableAccounts
	}
	maxConcurrency := account.SchedulingConcurrency()
	acquired, err := s.tryAcquireAccountSlot(ctx, account.ID, maxConcurrency)
	if err == nil && acquired != nil && acquired.Acquired {
		return &AccountSelectionResult{Account: account, Acquired: true, ReleaseFunc: acquired.ReleaseFunc}, decision, nil
	}
	cfg := s.schedulingConfig()
	return &AccountSelectionResult{Account: account, WaitPlan: &AccountWaitPlan{
		AccountID: account.ID, MaxConcurrency: maxConcurrency,
		Timeout: cfg.StickySessionWaitTimeout, MaxWaiting: cfg.StickySessionMaxWaiting,
	}}, decision, nil
}
