package service

import (
	"encoding/json"
	"strings"
)

// GPT-5.5 retired from Codex with ChatGPT sign-in on 2026-10-14 at
// 19:00 UTC. API-key upstreams remain supported. Do not infer upstream
// eligibility from the API key a client uses to authenticate to this gateway.
// https://learn.chatgpt.com/docs/models#gpt-55-retirement
func isRetiredOpenAISubscriptionModel(account *Account, upstreamModel string) bool {
	if account == nil || !account.IsOpenAI() || (!account.IsOpenAIOAuthLike() && !account.IsShadow()) {
		return false
	}
	model := canonicalizeOpenAIModelAliasSpelling(upstreamModel)
	return model == "gpt-5.5" || strings.HasPrefix(model, "gpt-5.5-")
}

// Only remove entries blocked by retirement. Unknown models and other platforms
// retain their existing listing policy. An explicitly mapped replacement is
// allowed, but a public alias targeting retired GPT-5.5 is not.
func openAIModelRetiredForAccounts(accounts []Account, modelID string) bool {
	retired := false
	for i := range accounts {
		account := &accounts[i]
		if !account.IsOpenAI() {
			continue
		}
		target := resolveOpenAIAccountUpstreamModelForRequest(account, modelID, false)
		if isRetiredOpenAISubscriptionModel(account, target) {
			retired = true
		} else if accountCanAttemptMappedModel(account, modelID) {
			return false
		}
	}
	return retired
}

func filterRetiredOpenAIModelIDs(accounts []Account, models []string) []string {
	filtered := make([]string, 0, len(models))
	for _, model := range models {
		if !openAIModelRetiredForAccounts(accounts, model) {
			filtered = append(filtered, model)
		}
	}
	return filtered
}

// Entries must already use client-visible names, not raw upstream IDs. Resolve
// each public name exactly as routing does, after projection and before the
// final client ETag is calculated. Preserve unknown fields.
func filterRetiredOpenAIPublicModelsBody(body []byte, accounts []Account, codex bool) ([]byte, bool, error) {
	field, idField := "data", "id"
	if codex {
		field, idField = "models", "slug"
	}
	envelope, entries, err := modelCatalogEntries(body, field)
	if err != nil {
		return nil, false, err
	}
	filtered := make([]json.RawMessage, 0, len(entries))
	for _, raw := range entries {
		var entry map[string]json.RawMessage
		var id string
		if json.Unmarshal(raw, &entry) == nil {
			_ = json.Unmarshal(entry[idField], &id)
		}
		if !openAIModelRetiredForAccounts(accounts, id) {
			filtered = append(filtered, raw)
		}
	}
	if len(filtered) == len(entries) {
		return body, false, nil
	}
	envelope[field], err = json.Marshal(filtered)
	if err != nil {
		return nil, false, err
	}
	encoded, err := json.Marshal(envelope)
	return encoded, true, err
}

// Compact-only administrator mappings are evaluated against their actual
// target, without treating an old client-visible name as a retired target.
func supportsOpenAIRequestModel(account *Account, requestedModel string, requireCompact bool) bool {
	if isRetiredOpenAISubscriptionModel(account, resolveOpenAIAccountUpstreamModelForRequest(account, requestedModel, requireCompact)) {
		return false
	}
	return account.isModelMappingSupported(requestedModel)
}

// openAIAccountSchedulingModelFailureReason is shared by sticky selection,
// candidate filtering and database rechecks in both schedulers. A configured
// whitelist or mapping is an admission rule, not a reason to probe an unrelated
// upstream. Rejections exclude this candidate, never the entire group.
func openAIAccountSchedulingModelFailureReason(account *Account, requestedModel string, requireCompact bool) string {
	if account == nil || strings.TrimSpace(requestedModel) == "" {
		return ""
	}
	if account.IsOpenAIPassthroughEnabled() && account.IsOpenAIPassthroughModelFilterEnabled() && !account.IsModelSupported(requestedModel) {
		// Preserve the dedicated diagnostic for the explicit passthrough
		// source filter; forwarding still ignores its mapping targets.
		return "passthrough_model_filter"
	}
	upstreamModel := resolveOpenAIAccountUpstreamModelForRequest(account, requestedModel, requireCompact)
	if isRetiredOpenAISubscriptionModel(account, upstreamModel) {
		return "retired_subscription_model"
	}
	// Codex OAuth cannot serve models from unrelated provider families, even
	// when a mapping source matches.
	if account.IsOpenAIOAuthLike() && !isOpenAIOAuthServableModel(upstreamModel) {
		return "oauth_model_family_mismatch"
	}
	if !account.isModelMappingSupported(requestedModel) {
		// A matching compact-only rule also explicitly admits that compact
		// request, but must not grant access to ordinary Responses requests.
		if requireCompact && !account.IsOpenAIPassthroughEnabled() && !shouldForwardOpenAIResponsesViaRawChatCompletions(account) {
			if target, matched := account.ResolveCompactMappedModel(strings.TrimSpace(requestedModel)); matched && strings.TrimSpace(target) != "" {
				return ""
			}
		}
		return "model_not_supported"
	}
	return ""
}
