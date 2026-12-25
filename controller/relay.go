package controller

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/i18n"
	"eflow.local/new-api/logger"
	"eflow.local/new-api/middleware"
	"eflow.local/new-api/model"
	perfmetrics "eflow.local/new-api/pkg/perf_metrics"
	"eflow.local/new-api/relay"
	relaycommon "eflow.local/new-api/relay/common"
	relayconstant "eflow.local/new-api/relay/constant"
	"eflow.local/new-api/relay/helper"
	"eflow.local/new-api/service"
	"eflow.local/new-api/service/channel_limiter"
	"eflow.local/new-api/service/multi_key_scheduler"
	management "eflow.local/new-api/service/taskplugin"
	"eflow.local/new-api/setting"
	"eflow.local/new-api/setting/model_setting"
	"eflow.local/new-api/setting/operation_setting"
	"eflow.local/new-api/types"

	gopool "eflow.local/new-api/internal/drainpool"
	"github.com/samber/lo"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

func relayHandler(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	var err *types.NewAPIError
	switch info.RelayMode {
	case relayconstant.RelayModeImagesGenerations, relayconstant.RelayModeImagesEdits:
		err = relay.ImageHelper(c, info)
	case relayconstant.RelayModeAudioSpeech:
		fallthrough
	case relayconstant.RelayModeAudioTranslation:
		fallthrough
	case relayconstant.RelayModeAudioTranscription:
		err = relay.AudioHelper(c, info)
	case relayconstant.RelayModeRerank:
		err = relay.RerankHelper(c, info)
	case relayconstant.RelayModeEmbeddings:
		err = relay.EmbeddingHelper(c, info)
	case relayconstant.RelayModeResponses, relayconstant.RelayModeResponsesCompact:
		err = relay.ResponsesHelper(c, info)
	default:
		err = relay.TextHelper(c, info)
	}
	return err
}

func geminiRelayHandler(c *gin.Context, info *relaycommon.RelayInfo) *types.NewAPIError {
	var err *types.NewAPIError
	if strings.Contains(c.Request.URL.Path, "embed") {
		err = relay.GeminiEmbeddingHandler(c, info)
	} else {
		err = relay.GeminiHelper(c, info)
	}
	return err
}

func newRelayRequestError(err error) *types.NewAPIError {
	if common.IsRequestBodyTooLargeError(err) || errors.Is(err, common.ErrRequestBodyTooLarge) {
		return types.NewErrorWithStatusCode(err, types.ErrorCodeReadRequestBodyFailed, http.StatusRequestEntityTooLarge, types.ErrOptionWithSkipRetry())
	}
	if helper.IsRequestValidationError(err) {
		return types.NewError(err, types.ErrorCodeInvalidRequest, types.ErrOptionWithStatusCode(http.StatusBadRequest), types.ErrOptionWithSkipRetry())
	}
	return types.NewError(err, types.ErrorCodeInvalidRequest)
}

func Relay(c *gin.Context, relayFormat types.RelayFormat) {
	common.SetContextKey(c, constant.ContextKeyRelaySucceeded, false)

	requestId := c.GetString(common.RequestIdKey)
	relayRuntimePolicy := service.GetOrCreateRelayRuntimePolicy(c)
	channelFailurePolicy := relayRuntimePolicy.ChannelFailurePolicy
	//group := common.GetContextKeyString(c, constant.ContextKeyUsingGroup)
	//originalModel := common.GetContextKeyString(c, constant.ContextKeyOriginalModel)

	var (
		newAPIError *types.NewAPIError
		ws          *websocket.Conn
	)

	if relayFormat == types.RelayFormatOpenAIRealtime {
		var err error
		ws, err = upgrader.Upgrade(c.Writer, c.Request, nil)
		if err != nil {
			helper.WssError(c, ws, types.NewError(err, types.ErrorCodeGetChannelFailed, types.ErrOptionWithSkipRetry()).ToOpenAIError())
			return
		}
		defer ws.Close()
	}

	defer func() {
		if newAPIError != nil {
			if types.IsClientClosedRequestError(newAPIError) {
				// eflow: logged once, as a client cancellation (499), not as an
				// upstream error. The 499 below normally reaches nobody.
				logger.LogWarn(c, fmt.Sprintf("relay cancelled by client (499), channels tried: %v: %s",
					c.GetStringSlice("use_channel"), common.LocalLogPreview(newAPIError.Error())))
			} else {
				logger.LogError(c, fmt.Sprintf("relay error: %s", common.LocalLogPreview(newAPIError.MaskSensitiveError())))
			}
			newAPIError = newAPIError.ForClient(requestId)
			if relayFormat != types.RelayFormatOpenAIRealtime && relayFormat != types.RelayFormatOpenAIResponses &&
				c.Writer.Written() && strings.HasPrefix(c.Writer.Header().Get("Content-Type"), "text/event-stream") {
				// A keepalive or partial output already committed the SSE response;
				// the final error goes out on the same stream.
				writeRelayStreamError(c, relayFormat, newAPIError)
				return
			}
			if relayFormat != types.RelayFormatOpenAIRealtime && !c.Writer.Written() {
				// SetEventStreamHeaders may have preset an SSE content type.
				c.Header("Content-Type", "application/json; charset=utf-8")
			}
			switch relayFormat {
			case types.RelayFormatOpenAIRealtime:
				helper.WssError(c, ws, newAPIError.ToOpenAIError())
			case types.RelayFormatClaude:
				c.JSON(newAPIError.StatusCode, gin.H{
					"type":  "error",
					"error": newAPIError.ToClaudeError(),
				})
			case types.RelayFormatOpenAIResponses:
				respondResponsesRelayError(c, newAPIError)
			default:
				c.JSON(newAPIError.StatusCode, gin.H{
					"error": newAPIError.ToOpenAIError(),
				})
			}
		}
	}()

	request, err := helper.GetAndValidateRequest(c, relayFormat)
	if err != nil {
		newAPIError = newRelayRequestError(err)
		return
	}

	relayInfo, err := relaycommon.GenRelayInfo(c, relayFormat, request, ws)
	if err != nil {
		newAPIError = types.NewError(err, types.ErrorCodeGenRelayInfoFailed)
		return
	}
	// Claude clients drop a stream that stays silent; keep it alive through
	// billing, channel selection and retries, not only while upstream answers.
	// The first ping waits one interval, so quick failures still get a JSON
	// status. Pings are not client output: retry and refund decisions ignore
	// them (relaycommon.ResponseOutputWritten).
	if generalSettings := operation_setting.GetGeneralSetting(); relayFormat == types.RelayFormatClaude &&
		relayInfo.IsStream && generalSettings.PingIntervalEnabled {
		defer helper.StartStreamKeepAlive(c, time.Duration(generalSettings.PingIntervalSeconds)*time.Second)()
	}
	if rateLimitErr := middleware.CheckUserModelRPM(c, relayInfo.OriginModelName); rateLimitErr != nil {
		newAPIError = rateLimitErr
		return
	}
	c.Set("risk_audit", relayInfo.RiskAudit)
	if riskErr := service.RiskControlBeforeRelay(c, relayInfo); riskErr != nil {
		newAPIError = riskErr
		c.Set("risk_audit", relayInfo.RiskAudit)
		service.RecordRiskBlockedAccess(c, relayInfo, service.GetBlockingDecisionFromAudit(relayInfo.RiskAudit))
		return
	}
	// meta is hoisted above the defer so the moderation hook can reference it.
	var meta *types.TokenCountMeta
	defer func() {
		c.Set("risk_audit", relayInfo.RiskAudit)
		service.RiskControlAfterRelay(c, relayInfo, newAPIError)
		// Async OpenAI moderation scoring; never blocks the relay path.
		// Failed-upstream requests (no client output) are filtered inside
		// EnqueueModerationFromRelay via the relay error.
		service.EnqueueModerationFromRelay(c, relayInfo, meta, newAPIError)
	}()

	sensitiveSettings := setting.GetSensitiveSettings()
	needSensitiveCheck := sensitiveSettings.ShouldCheckPrompt()
	needCountToken := constant.CountToken
	// Avoid building huge CombineText (strings.Join) when token counting and sensitive check are both disabled.
	if needSensitiveCheck || needCountToken {
		meta = request.GetTokenCountMeta()
	} else {
		meta = fastTokenCountMetaForPricing(request)
	}

	if needSensitiveCheck && meta != nil {
		contains, words := service.CheckSensitiveTextWithSettings(meta.CombineText, sensitiveSettings)
		if contains {
			logger.LogWarn(c, fmt.Sprintf("user sensitive words detected: %s", strings.Join(words, ", ")))
			newAPIError = types.NewError(err, types.ErrorCodeSensitiveWordsDetected)
			return
		}
	}

	tokens, err := service.EstimateRequestToken(c, meta, relayInfo)
	if err != nil {
		newAPIError = types.NewError(err, types.ErrorCodeCountTokenFailed)
		return
	}

	relayInfo.SetEstimatePromptTokens(tokens)

	priceData, err := helper.ModelPriceHelper(c, relayInfo, tokens, meta)
	if err != nil {
		newAPIError = types.NewError(err, types.ErrorCodeModelPriceError, types.ErrOptionWithStatusCode(http.StatusBadRequest))
		return
	}

	// common.SetContextKey(c, constant.ContextKeyTokenCountMeta, meta)

	if priceData.FreeModel {
		logger.LogInfo(c, fmt.Sprintf("模型 %s 免费，跳过预扣费", relayInfo.OriginModelName))
	} else {
		// eflow: QuotaToPreConsume may carry the default output estimate; only
		// the floor is required for the request to be accepted.
		newAPIError = service.PreConsumeBillingWithFloor(c, priceData.QuotaToPreConsume, priceData.QuotaToPreConsumeFloor, relayInfo)
		if newAPIError != nil {
			return
		}
	}

	defer func() {
		// Only return quota if downstream failed and quota was actually pre-consumed
		if newAPIError != nil {
			newAPIError = service.NormalizeViolationFeeErrorForRelay(newAPIError, relayInfo)
			if relayInfo.Billing != nil {
				relayInfo.Billing.Refund(c)
			}
			service.ChargeViolationFeeIfNeeded(c, relayInfo, newAPIError)
		}
	}()

	retryParam := &service.RetryParam{
		Ctx:         c,
		TokenGroup:  relayInfo.TokenGroup,
		ModelName:   relayInfo.OriginModelName,
		RequestPath: relayInfo.RequestURLPath,
		Retry:       common.GetPointer(0),
	}
	relayInfo.RetryIndex = 0
	relayInfo.LastError = nil

	// Channel rate-limit token from current iteration. We release it at the top of
	// the next iteration (before acquiring a new one) and via defer on function exit.
	// Token.Release uses sync.Once so double-release is safe.
	var rateLimitToken *channel_limiter.Token
	defer func() {
		if rateLimitToken != nil {
			rateLimitToken.Release()
		}
	}()

	for ; retryParam.GetRetry() <= channelFailurePolicy.RetryTimes; retryParam.IncreaseRetry() {
		relayInfo.RetryIndex = retryParam.GetRetry()
		if rateLimitToken != nil {
			rateLimitToken.Release()
			rateLimitToken = nil
		}
		// eflow: nobody is waiting for another attempt once the client left.
		if relaycommon.ClientRequestDone(c) {
			newAPIError = types.NewClientClosedRequestError(c.Request.Context().Err())
			relayInfo.LastError = newAPIError
			break
		}
		channel, channelErr := getChannelWithPolicy(c, relayInfo, retryParam, relayRuntimePolicy)
		if channelErr != nil {
			logger.LogError(c, channelErr.Error())
			if errors.Is(channelErr, model.ErrChannelsExhausted) && newAPIError != nil {
				break
			}
			newAPIError = channelErr
			break
		}
		if setupErr := middleware.SetupContextForSelectedChannel(c, channel, relayInfo.OriginModelName); setupErr != nil {
			relayInfo.LastError = setupErr
			newAPIError = setupErr
			if setupErr.IsSkipRetry() {
				break
			}
			continue
		}
		// Record every selected channel, including attempts whose billing
		// reservation cannot be prepared, for retry/audit diagnostics.
		addUsedChannel(c, channel.Id)
		// SetupContextForSelectedChannel already acquired the scheduler slot;
		// capture it before anything below can bail out so it is always released.
		reservation := captureSchedulerReservation(c, channel, relayInfo.OriginModelName)
		// Safety net for panics and future early returns. Normal branches release
		// immediately; sync.Once makes the deferred call harmless.
		defer reservation.release()
		// Auto-group retries can change the group multiplier after the initial
		// price snapshot. Refresh the reservation only after a channel was
		// selected and its context has been installed.
		if billingErr := service.PrepareTieredBillingForSelectedGroup(c, relayInfo); billingErr != nil {
			newAPIError = billingErr
			reservation.release()
			break
		}

		// Channel-level rate limit (RPM / concurrency).
		if rateLimitCfg := channel.GetSetting().RateLimit; channel_limiter.IsActive(rateLimitCfg) {
			token, decision := channel_limiter.Acquire(c.Request.Context(), channel.Id, rateLimitCfg)
			if decision.Allowed {
				rateLimitToken = token
			} else {
				// Hard affinity (SkipRetryOnFailure=true) demands that requests
				// stay on the original channel even at the cost of failing.
				// Honor that by overriding skip/queue with reject so we 429
				// instead of silently routing to a different channel.
				effectiveOnLimit := rateLimitCfg.OnLimit
				if service.ShouldSkipRetryAfterChannelAffinityFailure(c) {
					effectiveOnLimit = channel_limiter.OnLimitReject
				}

				logger.LogWarn(c, fmt.Sprintf("channel %d (%s) rate-limited: reason=%s, action=%s", channel.Id, channel.Name, decision.Reason, effectiveOnLimit))
				rlErr := types.NewErrorWithStatusCode(
					errors.New(i18n.T(c, i18n.MsgRelayChannelRateLimited, map[string]any{"Channel": channel.Name, "Reason": decision.Reason})),
					types.ErrorCodeChannelRateLimited,
					http.StatusTooManyRequests,
				)
				relayInfo.LastError = rlErr
				if effectiveOnLimit == channel_limiter.OnLimitReject {
					newAPIError = types.NewErrorWithStatusCode(
						errors.New(i18n.T(c, i18n.MsgRelayChannelRateLimited, map[string]any{"Channel": channel.Name, "Reason": decision.Reason})),
						types.ErrorCodeChannelRateLimited,
						http.StatusTooManyRequests,
						types.ErrOptionWithSkipRetry(),
					)
					reservation.release()
					break
				}
				// skip / queue-timeout / queue-full: signal the affinity layer
				// that this detour is rate-limit driven so it won't displace
				// the original cache-friendly channel via SwitchOnSuccess.
				common.SetContextKey(c, constant.ContextKeyRateLimitSkipped, true)
				reservation.release()
				continue
			}
		}

		bodyStorage, bodyErr := common.GetBodyStorage(c)
		if bodyErr != nil {
			// Ensure consistent 413 for oversized bodies even when error occurs later (e.g., retry path)
			if common.IsRequestBodyTooLargeError(bodyErr) || errors.Is(bodyErr, common.ErrRequestBodyTooLarge) {
				newAPIError = types.NewErrorWithStatusCode(bodyErr, types.ErrorCodeReadRequestBodyFailed, http.StatusRequestEntityTooLarge, types.ErrOptionWithSkipRetry())
			} else {
				newAPIError = types.NewErrorWithStatusCode(bodyErr, types.ErrorCodeReadRequestBodyFailed, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
			}
			reservation.release()
			break
		}
		c.Request.Body = io.NopCloser(bodyStorage)

		common.SetContextKey(c, constant.ContextKeyProtocolFallback, false)
		newAPIError = dispatchRelay(c, relayFormat, relayInfo)
		// eflow: the client left while this attempt ran (its upstream call was
		// cancelled with it). That is not a channel failure: no protocol
		// fallback, no retry, no auto-disable / error log / affinity eviction,
		// and the deferred refund returns the pre-consumed quota.
		if closedErr, gone := clientClosedRelayError(c, newAPIError); gone {
			newAPIError = closedErr
			relayInfo.LastError = newAPIError
			reservation.release()
			break
		}
		// eflow: a failed native attempt may retry once on the same channel
		// through Chat. Both attempts
		// count as one channel retry; only the final one feeds auto-disable.
		if newAPIError != nil && relayInfo.ProtocolAttemptMode == relaycommon.ProtocolAttemptNative {
			if fallbackErr, tried := tryProtocolChatFallback(c, relayFormat, relayInfo, channel, newAPIError); tried {
				newAPIError = fallbackErr
			}
		} else if relayInfo.ProtocolAttemptMode != "" {
			recordProtocolAttempt(c, channel.Id, relayInfo.ProtocolAttemptMode, newAPIError, "")
		}
		if closedErr, gone := clientClosedRelayError(c, newAPIError); gone {
			newAPIError = closedErr
			relayInfo.LastError = newAPIError
			reservation.release()
			break
		}

		if newAPIError == nil {
			relayInfo.LastError = nil
			reservation.success(relayInfo.GetEstimatePromptTokens())
			common.SetContextKey(c, constant.ContextKeyRelaySucceeded, true)
			return
		}

		matchStatusCode, matchErrorCode, matchMessage := getErrorFilterMatchInput(newAPIError)
		newAPIError = service.NormalizeViolationFeeError(newAPIError, channel.Type)
		applyChannelErrorFilter(newAPIError, channel.GetSetting().ErrorFilterRules, matchStatusCode, matchErrorCode, matchMessage)
		relayInfo.LastError = newAPIError
		// 给 multi-key 调度器报上游错误：撞 RPM/429 时该 (key,model) 写 cool；
		// 其它错误只释放并发槽位。判断细节见 multi_key_scheduler.isRateLimitError。
		reservation.fail(matchStatusCode, matchMessage)

		processChannelError(c, *types.NewChannelError(channel.Id, channel.Type, channel.Name, channel.ChannelInfo.IsMultiKey, common.GetContextKeyString(c, constant.ContextKeyChannelKey), channel.GetAutoBan()), newAPIError, channelFailurePolicy)

		if !shouldRetry(c, newAPIError, channelFailurePolicy.RetryTimes-retryParam.GetRetry(), channelFailurePolicy) {
			break
		}
	}

	if newAPIError == nil && relayInfo.LastError != nil {
		// Every attempt was skipped by a channel rate limit: surface the last
		// skip error so the client gets a 429 and the pre-consumed quota is
		// refunded, instead of an empty 200.
		newAPIError = relayInfo.LastError
	}

	useChannel := c.GetStringSlice("use_channel")
	if len(useChannel) > 1 {
		retryLogStr := fmt.Sprintf("重试：%s", strings.Trim(strings.Join(strings.Fields(fmt.Sprint(useChannel)), "->"), "[]"))
		logger.LogInfo(c, retryLogStr)
	}
	if types.IsClientClosedRequestError(newAPIError) {
		perfmetrics.RecordRelayCancellation(relayInfo)
	}
	// eflow: a client cancellation is not a channel error sample.
	if newAPIError != nil && !types.IsClientClosedRequestError(newAPIError) {
		statusCode, _, message := getErrorFilterMatchInput(newAPIError)
		failedRelayInfo := relayInfo
		gopool.Go(func() {
			perfmetrics.RecordRelayErrorSample(failedRelayInfo, statusCode, message)
		})
	}
}

var upgrader = websocket.Upgrader{
	Subprotocols: []string{"realtime"}, // WS 握手支持的协议，如果有使用 Sec-WebSocket-Protocol，则必须在此声明对应的 Protocol TODO add other protocol
	CheckOrigin: func(r *http.Request) bool {
		return true // 允许跨域
	},
}

func dispatchRelay(c *gin.Context, relayFormat types.RelayFormat, relayInfo *relaycommon.RelayInfo) *types.NewAPIError {
	switch relayFormat {
	case types.RelayFormatOpenAIRealtime:
		return relay.WssHelper(c, relayInfo)
	case types.RelayFormatClaude:
		return relay.ClaudeHelper(c, relayInfo)
	case types.RelayFormatGemini:
		return geminiRelayHandler(c, relayInfo)
	default:
		return relayHandler(c, relayInfo)
	}
}

// tryProtocolChatFallback classifies a failed native attempt and, when the
// error allows it and the channel can fall back, repeats the request on the
// same channel through Chat. tried is false when no fallback ran; the native
// error then follows the normal retry rules.
func tryProtocolChatFallback(c *gin.Context, relayFormat types.RelayFormat, relayInfo *relaycommon.RelayInfo, channel *model.Channel, nativeErr *types.NewAPIError) (*types.NewAPIError, bool) {
	routing := model_setting.GetGlobalSettings().ProtocolRouting
	action, reason := service.ClassifyProtocolFailure(nativeErr, routing)
	recordProtocolAttempt(c, channel.Id, relaycommon.ProtocolAttemptNative, nativeErr, reason)
	if action == service.ProtocolFailureReturn {
		return types.NewErrorWithStatusCode(nativeErr.Err, nativeErr.GetErrorCode(), nativeErr.StatusCode, types.ErrOptionWithSkipRetry()), true
	}
	if action != service.ProtocolFailureChatFallback || c.Writer.Written() || relaycommon.ResponseOutputWritten(c) {
		return nativeErr, false
	}
	if !protocolChatFallbackAllowed(relayInfo, channel) {
		return nativeErr, false
	}
	logger.LogInfo(c, fmt.Sprintf("protocol routing: channel #%d native %s failed (%s, status %d), retrying through Chat", channel.Id, relayInfo.RequestURLPath, reason, nativeErr.StatusCode))
	if operation_setting.ErrorLogEnabled() && types.IsRecordErrorLog(nativeErr) {
		recordProtocolNativeErrorLog(c, channel, nativeErr)
	}
	storage, err := common.GetBodyStorage(c)
	if err != nil {
		return nativeErr, false
	}
	c.Request.Body = io.NopCloser(storage)
	common.SetContextKey(c, constant.ContextKeyProtocolFallback, true)
	defer common.SetContextKey(c, constant.ContextKeyProtocolFallback, false)
	fallbackErr := dispatchRelay(c, relayFormat, relayInfo)
	recordProtocolAttempt(c, channel.Id, relaycommon.ProtocolAttemptChatFallback, fallbackErr, "")
	return fallbackErr, true
}

// protocolChatFallbackAllowed reports whether the failed native attempt's
// route allows a same-channel Chat fallback (fallback_to_chat) and the
// channel does not pass request bodies through.
func protocolChatFallbackAllowed(relayInfo *relaycommon.RelayInfo, channel *model.Channel) bool {
	return relayInfo != nil && relayInfo.RouteFallbackToChat && !model.ChannelPassThroughBody(channel)
}

// recordProtocolAttempt appends one attempt to the admin-only protocol log.
func recordProtocolAttempt(c *gin.Context, channelID int, mode string, apiErr *types.NewAPIError, reason string) {
	attempt := map[string]any{"channel_id": channelID, "mode": mode, "status": http.StatusOK}
	if apiErr != nil {
		attempt["status"] = apiErr.StatusCode
	}
	if reason != "" {
		attempt["fallback_reason"] = reason
	}
	attempts, _ := common.GetContextKeyType[[]map[string]any](c, constant.ContextKeyProtocolAttempts)
	common.SetContextKey(c, constant.ContextKeyProtocolAttempts, append(attempts, attempt))
}

// recordProtocolNativeErrorLog keeps the failed native attempt in the error
// log without feeding channel auto-disable.
func recordProtocolNativeErrorLog(c *gin.Context, channel *model.Channel, nativeErr *types.NewAPIError) {
	other := map[string]any{
		"error_type":  nativeErr.GetErrorType(),
		"error_code":  nativeErr.GetErrorCode(),
		"status_code": nativeErr.StatusCode,
		"admin_info":  map[string]any{"use_channel": c.GetStringSlice("use_channel"), "protocol_attempt": relaycommon.ProtocolAttemptNative},
	}
	if c.Request != nil && c.Request.URL != nil {
		other["request_path"] = c.Request.URL.Path
	}
	startTime := common.GetContextKeyTime(c, constant.ContextKeyRequestStartTime)
	if startTime.IsZero() {
		startTime = time.Now()
	}
	model.RecordErrorLog(c, c.GetInt("id"), channel.Id, c.GetString("original_model"), c.GetString("token_name"),
		nativeErr.MaskSensitiveErrorWithStatusCode(), c.GetInt("token_id"), int(time.Since(startTime).Seconds()),
		common.GetContextKeyBool(c, constant.ContextKeyIsStream), c.GetString("group"), other)
}

func addUsedChannel(c *gin.Context, channelId int) {
	useChannel := c.GetStringSlice("use_channel")
	useChannel = append(useChannel, fmt.Sprintf("%d", channelId))
	c.Set("use_channel", useChannel)
}

func fastTokenCountMetaForPricing(request dto.Request) *types.TokenCountMeta {
	if request == nil {
		return &types.TokenCountMeta{}
	}
	meta := &types.TokenCountMeta{
		TokenType: types.TokenTypeTokenizer,
	}
	switch r := request.(type) {
	case *dto.GeneralOpenAIRequest:
		maxCompletionTokens := lo.FromPtrOr(r.MaxCompletionTokens, uint(0))
		maxTokens := lo.FromPtrOr(r.MaxTokens, uint(0))
		if maxCompletionTokens > maxTokens {
			meta.MaxTokens = int(maxCompletionTokens)
		} else {
			meta.MaxTokens = int(maxTokens)
		}
	case *dto.OpenAIResponsesRequest:
		meta.MaxTokens = int(lo.FromPtrOr(r.MaxOutputTokens, uint(0)))
	case *dto.ClaudeRequest:
		meta.MaxTokens = int(lo.FromPtr(r.MaxTokens))
	case *dto.ImageRequest:
		// Pricing for image requests depends on ImagePriceRatio; safe to compute even when CountToken is disabled.
		return r.GetTokenCountMeta()
	default:
		// Best-effort: leave CombineText empty to avoid large allocations.
	}
	return meta
}

func getChannel(c *gin.Context, info *relaycommon.RelayInfo, retryParam *service.RetryParam) (*model.Channel, *types.NewAPIError) {
	return getChannelWithPolicy(c, info, retryParam, service.GetOrCreateRelayRuntimePolicy(c))
}

func getChannelWithPolicy(c *gin.Context, info *relaycommon.RelayInfo, retryParam *service.RetryParam, runtimePolicy service.RelayRuntimePolicy) (*model.Channel, *types.NewAPIError) {
	if retryParam.GetRetry() == 0 {
		if channel, ok := common.GetContextKeyType[*model.Channel](c, constant.ContextKeySelectedChannel); ok && channel != nil {
			return channel, nil
		}
		return nil, types.NewError(errors.New("selected channel is missing"), types.ErrorCodeGetChannelFailed, types.ErrOptionWithSkipRetry())
	}
	channel, selectGroup, err := service.CacheGetRandomSatisfiedChannelWithPolicy(retryParam, runtimePolicy)

	if errors.Is(err, model.ErrChannelsExhausted) {
		// eflow: every candidate was tried; the caller keeps the last upstream error.
		return nil, types.NewError(err, types.ErrorCodeGetChannelFailed, types.ErrOptionWithSkipRetry())
	}
	if err != nil {
		return nil, types.NewError(errors.New(i18n.T(c, i18n.MsgRelayRetryGetChannelFailed, map[string]any{"Group": selectGroup, "Model": info.OriginModelName, "Error": err.Error()})), types.ErrorCodeGetChannelFailed, types.ErrOptionWithSkipRetry())
	}
	if channel == nil {
		return nil, types.NewError(errors.New(i18n.T(c, i18n.MsgRelayRetryNoAvailableChannel, map[string]any{"Group": selectGroup, "Model": info.OriginModelName})), types.ErrorCodeGetChannelFailed, types.ErrOptionWithSkipRetry())
	}

	// Only refresh pricing after selection succeeds. A failed lookup must not
	// mutate the billing snapshot or the group used by the eventual retry.
	info.PriceData.GroupRatioInfo = helper.HandleGroupRatio(c, info)

	return channel, nil
}

// schedulerReservation snapshots one successful scheduler Acquire. It owns
// exactly one release; context/channel mutations during retries cannot make it
// release another key's slot.
type schedulerReservation struct {
	once      sync.Once
	ctx       context.Context
	channelID int
	keyFp     string
	model     string
	cfg       *dto.SchedulerConfig
}

func captureSchedulerReservation(c *gin.Context, ch *model.Channel, modelName string) *schedulerReservation {
	if ch == nil || !ch.ChannelInfo.IsMultiKey || !multi_key_scheduler.IsEnabledFor(ch.ChannelInfo.SchedulerConfig) {
		return nil
	}
	keyFp := schedulerKeyFp(c)
	if keyFp == "" {
		return nil
	}
	return &schedulerReservation{
		ctx:       c.Request.Context(),
		channelID: ch.Id,
		keyFp:     keyFp,
		model:     modelName,
		cfg:       ch.ChannelInfo.SchedulerConfig,
	}
}

func (r *schedulerReservation) release() {
	if r == nil {
		return
	}
	r.once.Do(func() {
		multi_key_scheduler.ReportError(r.ctx, r.channelID, r.keyFp, r.model, 0, "", r.cfg)
	})
}

func (r *schedulerReservation) success(tokens int) {
	if r == nil {
		return
	}
	r.once.Do(func() {
		multi_key_scheduler.ReportSuccess(r.ctx, r.channelID, r.keyFp, r.model, tokens, r.cfg)
	})
}

func (r *schedulerReservation) fail(statusCode int, message string) {
	if r == nil {
		return
	}
	r.once.Do(func() {
		multi_key_scheduler.ReportError(r.ctx, r.channelID, r.keyFp, r.model, statusCode, message, r.cfg)
	})
}

// schedulerKeyFp 从 ctx 反推当前请求选中的 key 指纹。
// distributor.go 设置 ContextKeyChannelKey 为明文 key，本函数 hash 一次返回 16 字节指纹，
// 与 scheduler.Acquire 当初写 Redis 时用的指纹一致。
func schedulerKeyFp(c *gin.Context) string {
	key := common.GetContextKeyString(c, constant.ContextKeyChannelKey)
	if key == "" {
		return ""
	}
	return multi_key_scheduler.KeyFingerprint(key)
}

func getErrorFilterMatchInput(apiErr *types.NewAPIError) (statusCode int, errorCode string, message string) {
	if apiErr == nil {
		return 0, "", ""
	}
	// Match the same masked provider text as before. Public redaction must
	// not change whether an existing rule retries or rewrites a failure.
	oaiErr := types.OpenAIError{Code: apiErr.GetErrorCode(), Message: apiErr.Error()}
	if provider, ok := apiErr.RelayError.(types.OpenAIError); ok {
		oaiErr = provider
	}
	if apiErr.GetErrorCode() != types.ErrorCodeCountTokenFailed {
		oaiErr.Message = common.MaskSensitiveInfo(oaiErr.Message)
	}
	if oaiErr.Code == nil {
		return apiErr.StatusCode, "", oaiErr.Message
	}
	return apiErr.StatusCode, fmt.Sprintf("%v", oaiErr.Code), oaiErr.Message
}

func applyChannelErrorFilter(apiErr *types.NewAPIError, rules []dto.ErrorFilterRule, statusCode int, errorCode string, message string) {
	if apiErr == nil || len(rules) == 0 {
		return
	}

	matched, rule := service.MatchErrorFilter(rules, statusCode, errorCode, message)
	if !matched || rule == nil {
		return
	}

	switch strings.ToLower(strings.TrimSpace(rule.Action)) {
	case "rewrite":
		if rule.RewriteMessage != "" {
			apiErr.SetMessage(rule.RewriteMessage)
		}
		apiErr.SetSkipRetry(true)
	case "replace":
		if rule.ReplaceStatusCode > 0 {
			apiErr.SetStatusCode(rule.ReplaceStatusCode)
		}
		if rule.ReplaceMessage != "" {
			apiErr.SetMessage(rule.ReplaceMessage)
		}
		apiErr.SetSkipRetry(true)
	case "retry":
		apiErr.SetForceRetry(true)
	}
}

// writeRelayStreamError sends the final relay error as an event on an SSE
// response that is already committed.
func writeRelayStreamError(c *gin.Context, format types.RelayFormat, apiError *types.NewAPIError) {
	helper.StreamErrorData(c, format, apiError)
}

func respondResponsesRelayError(c *gin.Context, apiErr *types.NewAPIError) {
	if c.Request.Context().Err() != nil {
		return
	}
	if c.Writer.Written() && strings.HasPrefix(c.Writer.Header().Get("Content-Type"), "text/event-stream") {
		openaiErr := apiErr.ToOpenAIError()
		data, err := common.Marshal(gin.H{"type": "error", "code": openaiErr.Code, "message": openaiErr.Message, "param": openaiErr.Param})
		if err == nil {
			_ = helper.ResponseChunkData(c, dto.ResponsesStreamResponse{Type: "error"}, string(data))
		}
		return
	}
	c.Writer.Header().Set("Content-Type", "application/json")
	c.JSON(apiErr.StatusCode, gin.H{"error": apiErr.ToOpenAIError()})
}

// clientClosedRelayError reports whether a failed attempt ended with the
// client gone and returns it as a client-closed (499) error. Such an error
// skips retry, protocol fallback and every form of channel failure accounting.
func clientClosedRelayError(c *gin.Context, apiErr *types.NewAPIError) (*types.NewAPIError, bool) {
	if apiErr == nil || !relaycommon.ClientRequestDone(c) {
		return apiErr, false
	}
	if types.IsClientClosedRequestError(apiErr) {
		return apiErr, true
	}
	return types.NewClientClosedRequestError(apiErr), true
}

func shouldRetry(c *gin.Context, openaiErr *types.NewAPIError, retryTimes int, policy operation_setting.ChannelFailurePolicy) bool {
	if openaiErr == nil {
		return false
	}
	// eflow: nobody waits for a retry once the client left, force-retry rules included.
	if types.IsClientClosedRequestError(openaiErr) || relaycommon.ClientRequestDone(c) {
		return false
	}
	// A stream that delivered output cannot be replaced, including by a
	// force-retry rule. Even a heartbeat commits a response to this attempt.
	if c.Writer.Written() || relaycommon.ResponseOutputWritten(c) {
		return false
	}
	if openaiErr.IsForceRetry() {
		return true
	}
	if service.ShouldSkipRetryAfterChannelAffinityFailure(c) {
		// Hard affinity normally refuses cross-channel retry to keep the
		// per-conversation prompt cache warm on one channel. But a dead channel
		// serves no cache anyway — when failover-on-channel-down is enabled and
		// the pinned channel returned a channel-down error, fall through to the
		// normal retry rules so the request escapes to a sibling channel instead
		// of failing outright. Non-channel errors (e.g. 400) still skip retry.
		if !(service.ChannelAffinityFailoverOnChannelDownEnabledForRequest(c) && service.IsChannelDownError(openaiErr)) {
			return false
		}
	}
	// An admin token pinned to one channel must never be rerouted, even for
	// channel-level errors that otherwise always retry elsewhere.
	if _, ok := c.Get("specific_channel_id"); ok {
		return false
	}
	if types.IsChannelError(openaiErr) {
		return true
	}
	if types.IsSkipRetryError(openaiErr) {
		return false
	}
	if retryTimes <= 0 {
		return false
	}
	code := openaiErr.StatusCode
	if code >= 200 && code < 300 {
		return false
	}
	if code < 100 || code > 599 {
		return true
	}
	if operation_setting.IsAlwaysSkipRetryCode(openaiErr.GetErrorCode()) {
		return false
	}
	return policy.ShouldRetryByStatusCode(code)
}

func processChannelError(c *gin.Context, channelError types.ChannelError, err *types.NewAPIError, policy operation_setting.ChannelFailurePolicy) {
	logger.LogError(c, fmt.Sprintf("channel error (channel #%d, status code: %d): %s", channelError.ChannelId, err.StatusCode, common.LocalLogPreview(err.Error())))
	// Self-heal channel affinity: if the affinity-pinned channel just failed with
	// a channel-down error, evict its stale pin so the next request for this
	// conversation re-selects a healthy channel instead of re-hitting the corpse
	// until the affinity TTL expires. No-op unless failover-on-channel-down is on.
	service.EvictChannelAffinityOnChannelDown(c, err)
	// 不要使用context获取渠道信息，异步处理时可能会出现渠道信息不一致的情况
	// do not use context to get channel info, there may be inconsistent channel info when processing asynchronously
	if !err.IsSkipRetry() && service.ShouldDisableChannelWithPolicy(err, policy) && channelError.AutoBan {
		gopool.Go(func() {
			service.DisableChannel(channelError, err.MaskSensitiveErrorWithStatusCode())
		})
	}

	if operation_setting.ErrorLogEnabled() && types.IsRecordErrorLog(err) {
		// 保存错误日志到mysql中
		userId := c.GetInt("id")
		tokenName := c.GetString("token_name")
		modelName := c.GetString("original_model")
		tokenId := c.GetInt("token_id")
		userGroup := c.GetString("group")
		channelId := c.GetInt("channel_id")
		other := make(map[string]any)
		if c.Request != nil && c.Request.URL != nil {
			other["request_path"] = c.Request.URL.Path
		}
		other["error_type"] = err.GetErrorType()
		other["error_code"] = err.GetErrorCode()
		other["status_code"] = err.StatusCode
		other["channel_id"] = channelId
		other["channel_name"] = c.GetString("channel_name")
		other["channel_type"] = c.GetInt("channel_type")
		adminInfo := make(map[string]any)
		adminInfo["use_channel"] = c.GetStringSlice("use_channel")
		if attempts, ok := common.GetContextKeyType[[]map[string]any](c, constant.ContextKeyProtocolAttempts); ok && len(attempts) > 0 {
			adminInfo["protocol_attempts"] = attempts
		}
		isMultiKey := common.GetContextKeyBool(c, constant.ContextKeyChannelIsMultiKey)
		if isMultiKey {
			adminInfo["is_multi_key"] = true
			adminInfo["multi_key_index"] = common.GetContextKeyInt(c, constant.ContextKeyChannelMultiKeyIndex)
		}
		service.AppendChannelAffinityAdminInfo(c, adminInfo)
		other["admin_info"] = adminInfo
		if rawAudit, ok := c.Get("risk_audit"); ok {
			if audit, ok := rawAudit.(*types.RiskAudit); ok {
				service.AppendRiskAuditToOther(other, audit)
			}
		}
		startTime := common.GetContextKeyTime(c, constant.ContextKeyRequestStartTime)
		if startTime.IsZero() {
			startTime = time.Now()
		}
		useTimeSeconds := int(time.Since(startTime).Seconds())
		model.RecordErrorLog(c, userId, channelId, modelName, tokenName, err.MaskSensitiveErrorWithStatusCode(), tokenId, useTimeSeconds, common.GetContextKeyBool(c, constant.ContextKeyIsStream), userGroup, other)
	}

}

func RelayMidjourney(c *gin.Context) {
	relayInfo, err := relaycommon.GenRelayInfo(c, types.RelayFormatMjProxy, nil, nil)

	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"description": fmt.Sprintf("failed to generate relay info: %s", err.Error()),
			"type":        "upstream_error",
			"code":        4,
		})
		return
	}

	var mjErr *dto.MidjourneyResponse
	switch relayInfo.RelayMode {
	case relayconstant.RelayModeMidjourneyNotify:
		mjErr = relay.RelayMidjourneyNotify(c)
	case relayconstant.RelayModeMidjourneyTaskFetch, relayconstant.RelayModeMidjourneyTaskFetchByCondition:
		mjErr = relay.RelayMidjourneyTask(c, relayInfo.RelayMode)
	case relayconstant.RelayModeMidjourneyTaskImageSeed:
		mjErr = relay.RelayMidjourneyTaskImageSeed(c)
	case relayconstant.RelayModeSwapFace:
		mjErr = relay.RelaySwapFace(c, relayInfo)
	default:
		mjErr = relay.RelayMidjourneySubmit(c, relayInfo)
	}
	//err = relayMidjourneySubmit(c, relayMode)
	log.Println(mjErr)
	if mjErr != nil {
		statusCode := http.StatusBadRequest
		if mjErr.Code == 30 {
			mjErr.Result = i18n.T(c, i18n.MsgRelayGroupSaturated)
			statusCode = http.StatusTooManyRequests
		}
		c.JSON(statusCode, gin.H{
			"description": fmt.Sprintf("%s %s", mjErr.Description, mjErr.Result),
			"type":        "upstream_error",
			"code":        mjErr.Code,
		})
		channelId := c.GetInt("channel_id")
		logger.LogError(c, fmt.Sprintf("relay error (channel #%d, status code %d): %s", channelId, statusCode, fmt.Sprintf("%s %s", mjErr.Description, mjErr.Result)))
	}
}

func RelayNotImplemented(c *gin.Context) {
	err := types.OpenAIError{
		Message: "API not implemented",
		Type:    "new_api_error",
		Param:   "",
		Code:    "api_not_implemented",
	}
	c.JSON(http.StatusNotImplemented, gin.H{
		"error": err,
	})
}

func RelayNotFound(c *gin.Context) {
	err := types.OpenAIError{
		Message: fmt.Sprintf("Invalid URL (%s %s)", c.Request.Method, c.Request.URL.Path),
		Type:    "invalid_request_error",
		Param:   "",
		Code:    "",
	}
	c.JSON(http.StatusNotFound, gin.H{
		"error": err,
	})
}

func RelayTaskFetch(c *gin.Context) {
	relayInfo, err := relaycommon.GenRelayInfo(c, types.RelayFormatTask, nil, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, &dto.TaskError{
			Code:       "gen_relay_info_failed",
			Message:    err.Error(),
			StatusCode: http.StatusInternalServerError,
		})
		return
	}
	if taskErr := relay.RelayTaskFetch(c, relayInfo.RelayMode); taskErr != nil {
		respondTaskError(c, taskErr)
	}
}

func RelayTask(c *gin.Context) {
	relayRuntimePolicy := service.GetOrCreateRelayRuntimePolicy(c)
	channelFailurePolicy := relayRuntimePolicy.ChannelFailurePolicy
	relayInfo, err := relaycommon.GenRelayInfo(c, types.RelayFormatTask, nil, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, &dto.TaskError{
			Code:       "gen_relay_info_failed",
			Message:    err.Error(),
			StatusCode: http.StatusInternalServerError,
		})
		return
	}

	if service.TaskPublicRoute(c) != nil {
		relayInfo.RelayMode = relayconstant.RelayModeVideoSubmit
	}
	if taskErr := relay.ResolveOriginTask(c, relayInfo); taskErr != nil {
		respondTaskError(c, taskErr)
		return
	}

	var result *relay.TaskSubmitResult
	var taskErr *dto.TaskError
	defer func() {
		if taskErr != nil && relayInfo.Billing != nil {
			relayInfo.Billing.Refund(c)
		}
	}()

	retryParam := &service.RetryParam{
		Ctx:         c,
		TokenGroup:  relayInfo.TokenGroup,
		ModelName:   relayInfo.OriginModelName,
		RequestPath: relayInfo.RequestURLPath,
		Retry:       common.GetPointer(0),
	}

	for ; retryParam.GetRetry() <= channelFailurePolicy.RetryTimes; retryParam.IncreaseRetry() {
		var channel *model.Channel

		if lockedCh, ok := relayInfo.LockedChannel.(*model.Channel); ok && lockedCh != nil {
			channel = lockedCh
		} else {
			var channelErr *types.NewAPIError
			channel, channelErr = getChannelWithPolicy(c, relayInfo, retryParam, relayRuntimePolicy)
			if channelErr != nil {
				logger.LogError(c, channelErr.Error())
				if errors.Is(channelErr, model.ErrChannelsExhausted) && taskErr != nil {
					break
				}
				taskErr = service.TaskErrorWrapperLocal(channelErr.Err, "get_channel_failed", http.StatusInternalServerError)
				break
			}
		}
		if setupErr := middleware.SetupContextForSelectedChannel(c, channel, relayInfo.OriginModelName); setupErr != nil {
			taskErr = service.TaskErrorFromAPIError(setupErr)
			if setupErr.IsSkipRetry() {
				break
			}
			continue
		}
		reservation := captureSchedulerReservation(c, channel, relayInfo.OriginModelName)
		defer reservation.release()

		addUsedChannel(c, channel.Id)
		bodyStorage, bodyErr := common.GetBodyStorage(c)
		if bodyErr != nil {
			if common.IsRequestBodyTooLargeError(bodyErr) || errors.Is(bodyErr, common.ErrRequestBodyTooLarge) {
				taskErr = service.TaskErrorWrapperLocal(bodyErr, "read_request_body_failed", http.StatusRequestEntityTooLarge)
			} else {
				taskErr = service.TaskErrorWrapperLocal(bodyErr, "read_request_body_failed", http.StatusBadRequest)
			}
			reservation.release()
			break
		}
		c.Request.Body = io.NopCloser(bodyStorage)

		result, taskErr = relay.RelayTaskSubmit(c, relayInfo)
		if taskErr == nil {
			reservation.success(0)
			break
		}

		// eflow: the submit was cancelled because the client left; not a
		// channel failure. The deferred refund returns the pre-consumed quota.
		if relaycommon.ClientRequestDone(c) {
			reservation.release()
			logger.LogWarn(c, fmt.Sprintf("task submit cancelled by client (499), channel #%d: %s", channel.Id, common.LocalLogPreview(taskErr.Message)))
			taskErr.StatusCode = types.StatusClientClosedRequest
			taskErr.SkipRetry = true
			break
		}

		if !taskErr.LocalError {
			reservation.fail(taskErr.StatusCode, taskErr.Message)
			processChannelError(c,
				*types.NewChannelError(channel.Id, channel.Type, channel.Name, channel.ChannelInfo.IsMultiKey,
					common.GetContextKeyString(c, constant.ContextKeyChannelKey), channel.GetAutoBan()),
				types.NewOpenAIError(taskErr.Error, types.ErrorCodeBadResponseStatusCode, taskErr.StatusCode),
				channelFailurePolicy)
		} else {
			reservation.release()
		}

		if !shouldRetryTaskRelay(c, channel.Id, taskErr, channelFailurePolicy.RetryTimes-retryParam.GetRetry()) {
			break
		}
	}

	useChannel := c.GetStringSlice("use_channel")
	if len(useChannel) > 1 {
		retryLogStr := fmt.Sprintf("重试：%s", strings.Trim(strings.Join(strings.Fields(fmt.Sprint(useChannel)), "->"), "[]"))
		logger.LogInfo(c, retryLogStr)
	}

	// ── 成功：结算 + 日志 + 插入任务 ──
	if taskErr == nil {
		taskErr = completeTaskSubmission(c, relayInfo, result)
	}

	if taskErr != nil {
		respondTaskError(c, taskErr)
	}
}

// completeTaskSubmission publishes plugin acceptance only after billing and
// the task/source/reference transaction have succeeded.
func completeTaskSubmission(c *gin.Context, relayInfo *relaycommon.RelayInfo, result *relay.TaskSubmitResult) *dto.TaskError {
	if result != nil && result.SavedTask != nil {
		task := result.SavedTask
		if task.PrivateData.PluginContext != nil && task.PrivateData.PluginContext.PublicProtocol != "" {
			c.Header("X-Task-ID", task.TaskID)
			return publishPublicTask(c, task)
		}
		if result.Plugin.Key == "sunoapi" {
			var acknowledgement struct {
				Message string `json:"message"`
			}
			_ = common.Unmarshal(task.Data, &acknowledgement)
			c.JSON(http.StatusOK, dto.TaskResponse[string]{Code: "success", Message: acknowledgement.Message, Data: task.TaskID})
		} else {
			c.JSON(http.StatusOK, task.ToOpenAIVideo())
		}
		return nil
	}
	var taskErr *dto.TaskError
	if settleErr := service.SettleBilling(c, relayInfo, result.Quota); settleErr != nil {
		common.SysError("settle task billing error: " + settleErr.Error())
		taskErr = service.TaskErrorWrapperLocal(settleErr, "settle_task_billing_failed", http.StatusInternalServerError)
	} else {
		task := model.InitTask(result.Platform, relayInfo)
		task.PrivateData.UpstreamTaskID = result.UpstreamTaskID
		task.PrivateData.PluginContext = result.PluginContext
		task.PrivateData.TokenId = relayInfo.TokenId
		task.PrivateData.BillingContext = &model.TaskBillingContext{
			ModelPrice:      relayInfo.PriceData.ModelPrice,
			GroupRatio:      relayInfo.PriceData.GroupRatioInfo.GroupRatio,
			ModelRatio:      relayInfo.PriceData.ModelRatio,
			OtherRatios:     relayInfo.PriceData.OtherRatios,
			OriginModelName: relayInfo.OriginModelName,
			PerCallBilling:  common.StringsContains(constant.TaskPricePatches, relayInfo.OriginModelName) || relayInfo.PriceData.UsePrice,
		}
		task.Quota = result.Quota
		task.Data = result.TaskData
		task.Action = relayInfo.Action
		var insertErr error
		if result.Plugin != nil {
			version := management.TaskVersion{Key: result.Plugin.Key, Version: result.Plugin.Version, Factory: result.Plugin.Factory, SourceHash: result.Plugin.SourceHash}
			insertErr = func() error {
				task.PrivateData.Plugin = nil
				_, err := management.Default.CreatePluginTask(c.Request.Context(), *task, version)
				return err
			}()
		} else {
			insertErr = task.Insert()
		}
		if insertErr != nil {
			common.SysError("insert task error: " + insertErr.Error())
			if session, ok := relayInfo.Billing.(*service.BillingSession); ok {
				if compensateErr := session.Compensate(c); compensateErr != nil {
					common.SysError("compensate task billing error: " + compensateErr.Error())
				}
			}
			taskErr = service.TaskErrorWrapperLocal(insertErr, "insert_task_failed", http.StatusInternalServerError)
		} else {
			service.LogTaskConsumption(c, relayInfo)
			if result.Plugin != nil {
				if result.Plugin.Key == "sunoapi" {
					var acknowledgement struct {
						Message string `json:"message"`
					}
					_ = common.Unmarshal(result.TaskData, &acknowledgement)
					c.JSON(http.StatusOK, dto.TaskResponse[string]{Code: "success", Message: acknowledgement.Message, Data: relayInfo.PublicTaskID})
					return nil
				}
				response := dto.NewOpenAIVideo()
				response.ID = relayInfo.PublicTaskID
				response.TaskID = relayInfo.PublicTaskID
				response.Model = relayInfo.OriginModelName
				response.Status = dto.VideoStatusQueued
				response.CreatedAt = common.GetTimestamp()
				c.JSON(http.StatusOK, response)
			}
		}
	}
	return taskErr
}

// respondTaskError 统一输出 Task 错误响应（含 429 限流提示改写）
func respondTaskError(c *gin.Context, taskErr *dto.TaskError) {
	// eflow: an upstream refusal of our channel credentials or balance is not
	// the caller's authentication problem; clients that renew their token on
	// 401 would otherwise resubmit. Channel health already saw the real status.
	if taskErr.Code == "plugin_submission_rejected" {
		switch taskErr.StatusCode {
		case http.StatusUnauthorized, http.StatusPaymentRequired, http.StatusForbidden, http.StatusProxyAuthRequired:
			taskErr.StatusCode = http.StatusBadGateway
		}
	}
	if route := service.TaskPublicRoute(c); route != nil && route.Protocol == "openai_responses" {
		respondPublicTaskError(c, taskErr.StatusCode, taskErr.Code)
		return
	}
	if taskErr.StatusCode == http.StatusTooManyRequests {
		taskErr.Message = i18n.T(c, i18n.MsgRelayGroupUpstreamSaturated)
	}
	c.JSON(taskErr.StatusCode, taskErr)
}

func shouldRetryTaskRelay(c *gin.Context, channelId int, taskErr *dto.TaskError, retryTimes int) bool {
	if taskErr == nil || taskErr.SkipRetry {
		return false
	}
	if service.ShouldSkipRetryAfterChannelAffinityFailure(c) {
		return false
	}
	if retryTimes <= 0 {
		return false
	}
	if _, ok := c.Get("specific_channel_id"); ok {
		return false
	}
	if taskErr.StatusCode == http.StatusTooManyRequests {
		return true
	}
	if taskErr.StatusCode == 307 {
		return true
	}
	if taskErr.StatusCode/100 == 5 {
		// 超时不重试
		if operation_setting.IsAlwaysSkipRetryStatusCode(taskErr.StatusCode) {
			return false
		}
		return true
	}
	if taskErr.StatusCode == http.StatusBadRequest {
		return false
	}
	if taskErr.StatusCode == 408 {
		// azure处理超时不重试
		return false
	}
	if taskErr.LocalError {
		return false
	}
	if taskErr.StatusCode/100 == 2 {
		return false
	}
	return true
}
