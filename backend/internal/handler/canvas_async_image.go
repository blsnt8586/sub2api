package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// CanvasAsyncImageCreation 处理异步图像任务创建：POST /v1/images/generations。
func (h *OpenAIGatewayHandler) CanvasAsyncImageCreation(c *gin.Context) {
	h.handleCanvasAsyncImage(c, service.CanvasAsyncImageCreate, "")
}

// CanvasAsyncImageStatus 处理异步图像任务状态查询：GET /v1/images/:id。
func (h *OpenAIGatewayHandler) CanvasAsyncImageStatus(c *gin.Context) {
	h.handleCanvasAsyncImage(c, service.CanvasAsyncImageStatus, c.Param("id"))
}

// CanvasAsyncImageCancel 处理异步图像任务取消：POST /v1/images/:id/cancel。
func (h *OpenAIGatewayHandler) CanvasAsyncImageCancel(c *gin.Context) {
	h.handleCanvasAsyncImage(c, service.CanvasAsyncImageCancel, c.Param("id"))
}

// handleCanvasAsyncImage 是异步图像三端点的公共前置流程。
// 结构与 handleCanvasAudio / handleCanvasVideo 对齐：
// 鉴权 → 读 body → 计费资格检查（仅创建） → 选号 + failover 循环 → 转发。
func (h *OpenAIGatewayHandler) handleCanvasAsyncImage(c *gin.Context, endpoint service.CanvasAsyncImageEndpoint, taskID string) {
	c.Request = c.Request.WithContext(service.WithProviderRequestHealth(c.Request.Context()))
	streamStarted := false
	defer h.recoverResponsesPanic(c, &streamStarted)

	requestStart := time.Now()
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok {
		h.errorResponse(c, http.StatusUnauthorized, "authentication_error", "Invalid API key")
		return
	}
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		h.errorResponse(c, http.StatusInternalServerError, "api_error", "User context not found")
		return
	}

	isCreate := endpoint == service.CanvasAsyncImageCreate

	reqLog := requestLogger(
		c,
		"handler.openai_gateway.canvas_async_image",
		zap.Int64("user_id", subject.UserID),
		zap.Int64("api_key_id", apiKey.ID),
		zap.Any("group_id", apiKey.GroupID),
		zap.String("endpoint", string(endpoint)),
	)
	if !h.ensureResponsesDependencies(c, reqLog) {
		return
	}

	var body []byte
	var err error
	if isCreate {
		idempotencyKey := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
		if idempotencyKey == "" {
			h.errorResponse(c, http.StatusBadRequest, "idempotency_key_required", "Idempotency-Key header is required")
			return
		}
		if len(idempotencyKey) > 255 {
			h.errorResponse(c, http.StatusBadRequest, "idempotency_key_too_long", "Idempotency-Key must not exceed 255 characters")
			return
		}
		body, err = pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
		if err != nil {
			if maxErr, ok := extractMaxBytesError(err); ok {
				h.errorResponse(c, http.StatusRequestEntityTooLarge, "invalid_request_error", buildBodyTooLargeMessage(maxErr.Limit))
				return
			}
			h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "Failed to read request body")
			return
		}
		if len(body) == 0 {
			h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "Request body is empty")
			return
		}
	} else if strings.TrimSpace(taskID) == "" {
		h.errorResponse(c, http.StatusBadRequest, "invalid_request_error", "id is required")
		return
	}

	contentType := c.GetHeader("Content-Type")
	requestModel := service.ExtractCanvasAsyncImageModel(contentType, body)
	if isCreate && strings.TrimSpace(requestModel) == "" {
		h.errorResponse(c, http.StatusBadRequest, "invalid_request", "model is required")
		return
	}
	if isCreate {
		if verr := service.ValidateCanvasAsyncImageRequest(contentType, body); verr != nil {
			h.errorResponse(c, http.StatusBadRequest, "invalid_request", verr.Error())
			return
		}
	}

	reqLog = reqLog.With(zap.String("model", requestModel))
	setOpsRequestContext(c, requestModel, false)
	setOpsEndpointContext(c, "", int16(service.RequestTypeSync))

	if isCreate {
		if moderationBody := service.CanvasAsyncImageModerationBody(contentType, body); len(moderationBody) > 0 {
			decision := h.checkSecurityAudit(c, reqLog, apiKey, subject, service.ContentModerationProtocolOpenAIImages, requestModel, moderationBody)
			if decision != nil && !decision.AllowNextStage {
				h.openAISecurityAuditError(c, decision)
				return
			}
		}
		imageReleaseFunc, acquired := h.acquireImageGenerationSlot(c, streamStarted)
		if !acquired {
			return
		}
		if imageReleaseFunc != nil {
			defer imageReleaseFunc()
		}
	}

	if h.errorPassthroughService != nil {
		service.BindErrorPassthroughService(c, h.errorPassthroughService)
	}

	subscription, _ := middleware2.GetSubscriptionFromContext(c)
	service.SetOpsLatencyMs(c, service.OpsAuthLatencyMsKey, time.Since(requestStart).Milliseconds())

	userReleaseFunc, acquired := h.acquireResponsesUserSlot(c, subject.UserID, subject.Concurrency, false, &streamStarted, reqLog)
	if !acquired {
		return
	}
	if userReleaseFunc != nil {
		defer userReleaseFunc()
	}

	if isCreate {
		if err := h.billingCacheService.CheckBillingEligibility(c.Request.Context(), apiKey.User, apiKey, apiKey.Group, subscription, service.QuotaPlatform(c.Request.Context(), apiKey)); err != nil {
			reqLog.Info("canvas_async_image.billing_eligibility_check_failed", zap.Error(err))
			status, code, message, retryAfter := billingErrorDetails(err)
			if retryAfter > 0 {
				c.Header("Retry-After", strconv.Itoa(retryAfter))
			}
			h.errorResponse(c, status, code, message)
			return
		}
	}

	h.runCanvasAsyncImageForwardLoop(c, endpoint, taskID, body, contentType, requestModel, apiKey, subject, subscription, &streamStarted, reqLog)
}

// runCanvasAsyncImageForwardLoop 走与音频/视频一致的调度 + failover 循环。
//
// 选号必须传 service.PlatformCanvas：通用的 SelectAccountForModelWithExclusions
// 内部硬编码 PlatformOpenAI，会导致 avi2api 账号一个都命中不了。
func (h *OpenAIGatewayHandler) runCanvasAsyncImageForwardLoop(
	c *gin.Context,
	endpoint service.CanvasAsyncImageEndpoint,
	taskID string,
	body []byte,
	contentType string,
	requestModel string,
	apiKey *service.APIKey,
	subject middleware2.AuthSubject,
	subscription *service.UserSubscription,
	streamStarted *bool,
	reqLog *zap.Logger,
) {
	isCreate := endpoint == service.CanvasAsyncImageCreate

	// 状态查询 / 取消复用创建任务时绑定的账号（粘性会话）。
	var sessionHash string
	if isCreate {
		sessionHash = h.gatewayService.GenerateExplicitSessionHash(c, body)
	} else {
		sessionHash = service.CanvasAsyncImageTaskSessionHash(taskID)
	}

	requestCtx := c.Request.Context()
	failedAccountIDs := make(map[int64]struct{})
	sameAccountRetryCount := make(map[int64]int)
	profitVetoCount := 0
	var lastFailoverErr *service.UpstreamFailoverError
	switchCount := 0
	maxAccountSwitches := h.maxAccountSwitches
	if maxAccountSwitches <= 0 {
		maxAccountSwitches = 3
	}
	routingStart := time.Now()

	for {
		selection, scheduleDecision, err := h.gatewayService.SelectCanvasTaskAccount(
			requestCtx, apiKey.GroupID, sessionHash, requestModel, failedAccountIDs, isCreate,
		)
		if err != nil {
			reqLog.Warn("canvas_async_image.account_select_failed",
				zap.Error(err),
				zap.Int("excluded_account_count", len(failedAccountIDs)),
			)
			if len(failedAccountIDs) == 0 {
				cls := classifyNoAccountErrorFromGin(c, h.gatewayService, apiKey, requestModel, requestModel, service.PlatformCanvas)
				if !cls.ModelNotFound {
					markOpsRoutingCapacityLimitedIfNoAvailable(c, err)
				}
				h.errorResponse(c, cls.Status, cls.ErrType, cls.Message)
				return
			}
			if lastFailoverErr != nil {
				h.handleFailoverExhausted(c, lastFailoverErr, false)
			} else {
				h.errorResponse(c, http.StatusBadGateway, "api_error", "Upstream request failed")
			}
			return
		}
		if selection == nil || selection.Account == nil {
			cls := classifyNoAccountErrorFromGin(c, h.gatewayService, apiKey, requestModel, requestModel, service.PlatformCanvas)
			if !cls.ModelNotFound {
				markOpsRoutingCapacityLimited(c)
			}
			h.errorResponse(c, cls.Status, cls.ErrType, cls.Message)
			return
		}

		reqLog.Debug("canvas_async_image.account_schedule_decision",
			zap.String("layer", scheduleDecision.Layer),
			zap.Bool("sticky_session_hit", scheduleDecision.StickySessionHit),
			zap.Int("candidate_count", scheduleDecision.CandidateCount),
		)

		account := selection.Account
		setOpsSelectedAccount(c, account.ID, account.Platform)

		accountReleaseFunc, slotResult := h.acquireResponsesAccountSlot(c, apiKey.GroupID, sessionHash, selection, false, streamStarted, reqLog)
		if slotResult == openAISlotAcquireProfitVetoed {
			// 媒体路径已显式豁免利润门，此分支仅防御性兜底，受否决上限约束。[CUSTOM]
			if !recordOpenAIProfitVeto(failedAccountIDs, account.ID, &profitVetoCount) && !service.UsesProviderAccountFailover(requestCtx, account) {
				h.handleOpenAIProfitVetoExhausted(c, *streamStarted, reqLog, profitVetoCount)
				return
			}
			continue
		}
		if slotResult == openAISlotAcquireReselect {
			if !isCreate {
				h.errorResponse(c, http.StatusServiceUnavailable, "upstream_busy", "The account owning this task is busy")
				return
			}
			failedAccountIDs[account.ID] = struct{}{}
			continue
		}
		if slotResult != openAISlotAcquireOK {
			return
		}

		service.SetOpsLatencyMs(c, service.OpsRoutingLatencyMsKey, time.Since(routingStart).Milliseconds())
		forwardStart := time.Now()
		writerSizeBeforeForward := c.Writer.Size()
		result, err := func() (*service.OpenAIForwardResult, error) {
			defer func() {
				if accountReleaseFunc != nil {
					accountReleaseFunc()
				}
			}()
			return h.gatewayService.ForwardCanvasAsyncImage(requestCtx, c, account, endpoint, taskID, body, contentType)
		}()

		h.gatewayService.ObserveProviderRequestHealth(requestCtx, c, account, apiKey.GroupID, sessionHash, forwardStart, result, err)

		forwardDurationMs := time.Since(forwardStart).Milliseconds()
		upstreamLatencyMs, _ := getContextInt64(c, service.OpsUpstreamLatencyMsKey)
		responseLatencyMs := forwardDurationMs
		if upstreamLatencyMs > 0 && forwardDurationMs > upstreamLatencyMs {
			responseLatencyMs = forwardDurationMs - upstreamLatencyMs
		}
		service.SetOpsLatencyMs(c, service.OpsResponseLatencyMsKey, responseLatencyMs)

		if err != nil {
			var failoverErr *service.UpstreamFailoverError
			if errors.As(err, &failoverErr) {
				h.gatewayService.ReportOpenAIAccountScheduleResult(c.Request.Context(), account, requestModel, false, nil)
				if c.Writer.Size() != writerSizeBeforeForward {
					h.handleFailoverExhausted(c, failoverErr, true)
					return
				}
				if !isCreate || !failoverErr.ShouldRetryNextAccount() {
					h.handleFailoverExhausted(c, failoverErr, false)
					return
				}
				if failoverErr.RetryableOnSameAccount && !service.UsesProviderAccountFailover(requestCtx, account) {
					retryLimit := account.GetPoolModeRetryCount()
					if sameAccountRetryCount[account.ID] < retryLimit {
						sameAccountRetryCount[account.ID]++
						select {
						case <-requestCtx.Done():
							return
						case <-time.After(sameAccountRetryDelay):
						}
						continue
					}
				}
				h.gatewayService.RecordOpenAIAccountSwitch()
				failedAccountIDs[account.ID] = struct{}{}
				lastFailoverErr = failoverErr
				if switchCount >= maxAccountSwitches && failoverErr.Reason != service.UpstreamModelUnavailableReason && !service.UsesProviderAccountFailover(requestCtx, account) {
					h.handleFailoverExhausted(c, failoverErr, false)
					return
				}
				switchCount++
				reqLog.Warn("canvas_async_image.upstream_failover_switching",
					zap.Int64("account_id", account.ID),
					zap.Int("upstream_status", failoverErr.StatusCode),
					zap.Int("switch_count", switchCount),
				)
				continue
			}
			h.gatewayService.ReportOpenAIAccountScheduleResult(c.Request.Context(), account, requestModel, false, nil)
			if c.Writer.Size() == writerSizeBeforeForward {
				h.errorResponse(c, http.StatusBadGateway, "upstream_error", "Upstream request failed")
			}
			reqLog.Warn("canvas_async_image.forward_failed",
				zap.Int64("account_id", account.ID),
				zap.Error(err),
			)
			return
		}

		h.gatewayService.ReportOpenAIAccountScheduleResult(c.Request.Context(), account, requestModel, true, nil)
		if isCreate && strings.TrimSpace(result.ResponseID) != "" {
			if err := h.gatewayService.BindCanvasAsyncImageTaskAccount(requestCtx, apiKey.GroupID, result.ResponseID, account.ID); err != nil {
				reqLog.Warn("canvas_async_image.bind_task_account_failed",
					zap.Int64("account_id", account.ID),
					zap.String("task_id", result.ResponseID),
					zap.Error(err),
				)
			}
		}
		// 完成时扣费：仅当本次是轮询（非 create）且 service 层判定终态成功
		// （result.CanvasImageCount>0）时扣一次费。提交时不扣、失败/取消不扣。
		if !isCreate && shouldRecordCanvasAsyncCompletionUsage(result, "image") {
			recordCanvasAsyncCompletionUsage(c, h, reqLog, apiKey, subject, subscription, account, result, taskID)
		}
		reqLog.Debug("canvas_async_image.request_completed",
			zap.Int64("account_id", account.ID),
			zap.Int("switch_count", switchCount),
		)
		return
	}
}

// 完成时计费统一走 recordCanvasAsyncCompletionUsage（canvas_async_billing.go），
// 图像/视频/音频三端点共用，提交时不再扣费。
