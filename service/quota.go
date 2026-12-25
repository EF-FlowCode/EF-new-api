package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/i18n"
	"eflow.local/new-api/logger"
	"eflow.local/new-api/model"
	"eflow.local/new-api/pkg/billingbreakdown"
	"eflow.local/new-api/pkg/billingexpr"
	perfmetrics "eflow.local/new-api/pkg/perf_metrics"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/setting/ratio_setting"
	"eflow.local/new-api/setting/system_setting"
	"eflow.local/new-api/types"

	gopool "eflow.local/new-api/internal/drainpool"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

type TokenDetails struct {
	TextTokens  int
	AudioTokens int
	// eflow: 视频输入 token（阿里 qwen-omni），与文本同价，按 ModelRatio 计费
	VideoTokens int
}

type QuotaInfo struct {
	InputDetails  TokenDetails
	OutputDetails TokenDetails
	ModelName     string
	UsePrice      bool
	ModelPrice    float64
	ModelRatio    float64
	GroupRatio    float64
}

func hasCustomModelRatio(modelName string, currentRatio float64) bool {
	defaultRatio, exists := ratio_setting.GetDefaultModelRatioMap()[modelName]
	if !exists {
		return true
	}
	return currentRatio != defaultRatio
}

func calculateAudioQuota(info QuotaInfo) int {
	quota, _ := calculateAudioQuotaWithBreakdown(info)
	return quota
}

// calculateAudioQuotaWithBreakdown 计算音频 / 实时会话的扣费额度，并用同一批数值填写计费明细。
func calculateAudioQuotaWithBreakdown(info QuotaInfo) (int, *billingbreakdown.Breakdown) {
	qpu := common.GetQuotaPerUnit()
	b := &billingbreakdown.Breakdown{GroupRatio: info.GroupRatio}
	if info.UsePrice {
		modelPrice := decimal.NewFromFloat(info.ModelPrice)
		quotaPerUnit := decimal.NewFromFloat(qpu)
		groupRatio := decimal.NewFromFloat(info.GroupRatio)

		quota := modelPrice.Mul(quotaPerUnit).Mul(groupRatio)
		b.Mode = billingbreakdown.ModePerCall
		b.ModelPrice = info.ModelPrice
		b.Items = []billingbreakdown.Item{billingbreakdown.CountItem("per_call", "Per-call", billingbreakdown.UnitCalls, 1, info.ModelPrice, 1)}
		result := common.QuotaFromDecimal(quota.Truncate(0))
		return result, b.Finish(result, qpu)
	}

	completionRatio := decimal.NewFromFloat(ratio_setting.GetCompletionRatio(info.ModelName))
	audioRatio := decimal.NewFromFloat(ratio_setting.GetAudioRatio(info.ModelName))
	audioCompletionRatio := decimal.NewFromFloat(ratio_setting.GetAudioCompletionRatio(info.ModelName))

	groupRatio := decimal.NewFromFloat(info.GroupRatio)
	modelRatio := decimal.NewFromFloat(info.ModelRatio)
	ratio := groupRatio.Mul(modelRatio)

	inputTextTokens := decimal.NewFromInt(int64(info.InputDetails.TextTokens))
	outputTextTokens := decimal.NewFromInt(int64(info.OutputDetails.TextTokens))
	inputAudioTokens := decimal.NewFromInt(int64(info.InputDetails.AudioTokens))
	outputAudioTokens := decimal.NewFromInt(int64(info.OutputDetails.AudioTokens))
	// eflow: 视频输入 token 与文本同价，系数 1，最终随 modelRatio 结算
	inputVideoTokens := decimal.NewFromInt(int64(info.InputDetails.VideoTokens))

	b.Mode = billingbreakdown.ModeRatio
	b.ModelRatio = info.ModelRatio
	add := func(key, label string, tokens int, subRatio float64) {
		if tokens == 0 {
			return
		}
		b.Items = append(b.Items, billingbreakdown.RatioTokenItem(key, label, float64(tokens), info.ModelRatio, subRatio, qpu))
	}
	add("p", "Input", info.InputDetails.TextTokens, 1)
	add("c", "Output", info.OutputDetails.TextTokens, completionRatio.InexactFloat64())
	add("video", "Video In", info.InputDetails.VideoTokens, 1)
	add("ai", "Audio In", info.InputDetails.AudioTokens, audioRatio.InexactFloat64())
	add("ao", "Audio Out", info.OutputDetails.AudioTokens, audioRatio.Mul(audioCompletionRatio).InexactFloat64())

	quota := decimal.Zero
	quota = quota.Add(inputTextTokens)
	quota = quota.Add(inputVideoTokens)
	quota = quota.Add(outputTextTokens.Mul(completionRatio))
	quota = quota.Add(inputAudioTokens.Mul(audioRatio))
	quota = quota.Add(outputAudioTokens.Mul(audioRatio).Mul(audioCompletionRatio))

	quota = quota.Mul(ratio)

	// If ratio is not zero and quota is less than or equal to zero, set quota to 1
	if !ratio.IsZero() && quota.LessThanOrEqual(decimal.Zero) {
		quota = decimal.NewFromInt(1)
		b.Adjust = billingbreakdown.AdjustMinOne
	}

	result := common.QuotaFromDecimal(quota)
	return result, b.Finish(result, qpu)
}

// PreWssConsumeQuota gates a realtime session on its cumulative usage and keeps
// the reservation topped up to that total.
func PreWssConsumeQuota(ctx *gin.Context, relayInfo *relaycommon.RelayInfo, usage *dto.RealtimeUsage) error {
	if relayInfo.PriceData.UsePrice {
		return nil
	}
	userQuota, err := model.GetUserQuota(relayInfo.UserId, false)
	if err != nil {
		return err
	}

	token, err := model.GetTokenByKey(strings.TrimPrefix(relayInfo.TokenKey, "sk-"), false)
	if err != nil {
		return err
	}

	modelName := relayInfo.OriginModelName
	textInputTokens := usage.InputTokenDetails.TextTokens
	textOutTokens := usage.OutputTokenDetails.TextTokens
	audioInputTokens := usage.InputTokenDetails.AudioTokens
	audioOutTokens := usage.OutputTokenDetails.AudioTokens
	videoInputTokens := usage.InputTokenDetails.VideoTokens // eflow: 视频 token 按 ModelRatio 计费
	groupRatio := ratio_setting.GetGroupRatio(relayInfo.UsingGroup)
	modelRatio, _, _ := ratio_setting.GetModelRatio(modelName)

	autoGroup, exists := common.GetContextKey(ctx, constant.ContextKeyAutoGroup)
	if exists {
		groupRatio = ratio_setting.GetGroupRatio(autoGroup.(string))
		logger.LogDebug(ctx, "final group ratio: %f", groupRatio)
		relayInfo.UsingGroup = autoGroup.(string)
	}

	actualGroupRatio := groupRatio
	userGroupRatio, ok := GetUserGroupRatio(relayInfo.UserGroup, relayInfo.AdditionalCustomerTiers, relayInfo.UsingGroup)
	if ok {
		actualGroupRatio = userGroupRatio
	}

	quotaInfo := QuotaInfo{
		InputDetails: TokenDetails{
			TextTokens:  textInputTokens,
			AudioTokens: audioInputTokens,
			VideoTokens: videoInputTokens,
		},
		OutputDetails: TokenDetails{
			TextTokens:  textOutTokens,
			AudioTokens: audioOutTokens,
		},
		ModelName:  modelName,
		UsePrice:   relayInfo.PriceData.UsePrice,
		ModelRatio: modelRatio,
		GroupRatio: actualGroupRatio,
	}

	quota := calculateAudioQuota(quotaInfo)

	// quota is the cumulative cost of the session so far. Only the part not yet
	// reserved is new; the final PostWssConsumeQuota settles the whole session
	// once, so nothing is charged directly here.
	reserved := relayInfo.FinalPreConsumedQuota
	if relayInfo.Billing != nil {
		reserved = relayInfo.Billing.GetPreConsumedQuota()
	}
	need := quota - reserved
	if need <= 0 {
		return nil
	}

	if userQuota < need {
		return fmt.Errorf("user quota is not enough, user quota: %s, need quota: %s", logger.FormatQuota(userQuota), logger.FormatQuota(need))
	}

	if !token.UnlimitedQuota && token.RemainQuota < need {
		return fmt.Errorf("token quota is not enough, token remain quota: %s, need quota: %s", logger.FormatQuota(token.RemainQuota), logger.FormatQuota(need))
	}

	if relayInfo.Billing != nil {
		if err = relayInfo.Billing.Reserve(quota); err != nil {
			return err
		}
	} else {
		if err = PostConsumeQuota(relayInfo, need, 0, false); err != nil {
			return err
		}
		relayInfo.FinalPreConsumedQuota = quota
	}
	logger.LogInfo(ctx, "realtime streaming reserve quota success, total quota: "+fmt.Sprintf("%d", quota))
	return nil
}

// audioRatioLogContent 返回实时 / 音频消费日志的倍率正文：content 列的中文文本照旧，
// 另给一份结构化正文（other.content_parts，控制台按查看者语言显示）。
func audioRatioLogContent(usePrice bool, modelRatio, completionRatio, audioRatio, audioCompletionRatio, modelPrice, groupRatio float64) (string, []*common.Message) {
	if usePrice {
		return fmt.Sprintf("模型价格 %.2f，分组倍率 %.2f", modelPrice, groupRatio),
			[]*common.Message{common.NewMessage("Model price {{model_price}}, group ratio {{group_ratio}}", map[string]any{
				"model_price": fmt.Sprintf("%.2f", modelPrice),
				"group_ratio": fmt.Sprintf("%.2f", groupRatio),
			})}
	}
	return fmt.Sprintf("模型倍率 %.2f，补全倍率 %.2f，音频倍率 %.2f，音频补全倍率 %.2f，分组倍率 %.2f",
			modelRatio, completionRatio, audioRatio, audioCompletionRatio, groupRatio),
		[]*common.Message{common.NewMessage("Model ratio {{model_ratio}}, completion ratio {{completion_ratio}}, audio ratio {{audio_ratio}}, audio completion ratio {{audio_completion_ratio}}, group ratio {{group_ratio}}", map[string]any{
			"model_ratio":            fmt.Sprintf("%.2f", modelRatio),
			"completion_ratio":       fmt.Sprintf("%.2f", completionRatio),
			"audio_ratio":            fmt.Sprintf("%.2f", audioRatio),
			"audio_completion_ratio": fmt.Sprintf("%.2f", audioCompletionRatio),
			"group_ratio":            fmt.Sprintf("%.2f", groupRatio),
		})}
}

func PostWssConsumeQuota(ctx *gin.Context, relayInfo *relaycommon.RelayInfo, modelName string,
	usage *dto.RealtimeUsage, extraContent string) {

	var tieredResult *billingexpr.TieredResult
	wssTieredParams := billingexpr.TokenParams{
		P:   float64(usage.InputTokens),
		C:   float64(usage.OutputTokens),
		Len: float64(usage.InputTokens),
	}
	tieredOk, tieredQuota, tieredRes := TryTieredSettle(relayInfo, wssTieredParams)
	if tieredOk {
		tieredResult = tieredRes
	}

	useTimeSeconds := time.Now().Unix() - relayInfo.StartTime.Unix()
	textInputTokens := usage.InputTokenDetails.TextTokens
	textOutTokens := usage.OutputTokenDetails.TextTokens

	audioInputTokens := usage.InputTokenDetails.AudioTokens
	audioOutTokens := usage.OutputTokenDetails.AudioTokens
	videoInputTokens := usage.InputTokenDetails.VideoTokens // eflow: 视频 token 按 ModelRatio 计费

	tokenName := ctx.GetString("token_name")
	completionRatio := decimal.NewFromFloat(ratio_setting.GetCompletionRatio(modelName))
	audioRatio := decimal.NewFromFloat(ratio_setting.GetAudioRatio(relayInfo.OriginModelName))
	audioCompletionRatio := decimal.NewFromFloat(ratio_setting.GetAudioCompletionRatio(modelName))

	modelRatio := relayInfo.PriceData.ModelRatio
	groupRatio := relayInfo.PriceData.GroupRatioInfo.GroupRatio
	modelPrice := relayInfo.PriceData.ModelPrice
	usePrice := relayInfo.PriceData.UsePrice

	quotaInfo := QuotaInfo{
		InputDetails: TokenDetails{
			TextTokens:  textInputTokens,
			AudioTokens: audioInputTokens,
			VideoTokens: videoInputTokens,
		},
		OutputDetails: TokenDetails{
			TextTokens:  textOutTokens,
			AudioTokens: audioOutTokens,
		},
		ModelName: modelName,
		UsePrice:  usePrice,
		// eflow: 上游原样漏填 ModelPrice，按次计费的实时会话一直按 0 扣费。
		ModelPrice: modelPrice,
		ModelRatio: modelRatio,
		GroupRatio: groupRatio,
	}

	quota, audioBreakdown := calculateAudioQuotaWithBreakdown(quotaInfo)
	if tieredOk {
		quota = tieredQuota
	}

	totalTokens := usage.TotalTokens
	logContent, logParts := audioRatioLogContent(usePrice, modelRatio, completionRatio.InexactFloat64(),
		audioRatio.InexactFloat64(), audioCompletionRatio.InexactFloat64(), modelPrice, groupRatio)

	// record all the consume log even if quota is 0
	if totalTokens == 0 {
		// in this case, must be some error happened
		// we cannot just return, because we may have to return the pre-consumed quota
		quota = 0
		logContent += "（可能是上游超时）"
		logParts = append(logParts, common.NewMessage("Possibly an upstream timeout"))
		logger.LogError(ctx, fmt.Sprintf("total tokens is 0, cannot consume quota, userId %d, channelId %d, "+
			"tokenId %d, model %s， pre-consumed quota %d", relayInfo.UserId, relayInfo.ChannelId, relayInfo.TokenId, modelName, relayInfo.FinalPreConsumedQuota))
	}

	settlement := settleUsage(ctx, relayInfo, quota, totalTokens != 0)
	if settlement.Failed {
		part := settlement.logPart()
		logContent += "，" + part.Text
		logParts = append(logParts, part.Message)
	}

	logModel := modelName
	if extraContent != "" {
		logContent += ", " + extraContent
		// 附加正文是未结构化的原文，整条日志只显示 content。
		logParts = nil
	}
	other := GenerateWssOtherInfo(ctx, relayInfo, usage, modelRatio, groupRatio,
		completionRatio.InexactFloat64(), audioRatio.InexactFloat64(), audioCompletionRatio.InexactFloat64(), modelPrice, relayInfo.PriceData.GroupRatioInfo.GroupSpecialRatio)
	if tieredResult != nil {
		InjectTieredBillingInfo(other, relayInfo, tieredResult)
	}
	settlement.attachAdminInfo(other)
	billingbreakdown.Attach(other, settlement.breakdown(settledAudioBreakdown(ctx, relayInfo, audioBreakdown, tieredOk, tieredResult, wssTieredParams, nil, modelName, quota, totalTokens == 0), groupRatio))
	model.RecordConsumeLog(ctx, relayInfo.UserId, model.RecordConsumeLogParams{
		ChannelId:        relayInfo.ChannelId,
		PromptTokens:     usage.InputTokens,
		CompletionTokens: usage.OutputTokens,
		ModelName:        logModel,
		TokenName:        tokenName,
		Quota:            settlement.Charged,
		Content:          logContent,
		ContentParts:     logParts,
		TokenId:          relayInfo.TokenId,
		UseTimeSeconds:   int(useTimeSeconds),
		IsStream:         relayInfo.IsStream,
		Group:            relayInfo.UsingGroup,
		Other:            other,
	})
}

func CalcOpenRouterCacheCreateTokens(usage dto.Usage, priceData types.PriceData) int {
	return calcOpenRouterCacheCreateTokens(usage, priceData, common.GetQuotaPerUnit())
}

func calcOpenRouterCacheCreateTokens(usage dto.Usage, priceData types.PriceData, quotaPerUnit float64) int {
	if priceData.CacheCreationRatio == 1 {
		return 0
	}
	quotaPrice := priceData.ModelRatio / quotaPerUnit
	promptCacheCreatePrice := quotaPrice * priceData.CacheCreationRatio
	promptCacheReadPrice := quotaPrice * priceData.CacheRatio
	completionPrice := quotaPrice * priceData.CompletionRatio

	cost, _ := usage.Cost.(float64)
	totalPromptTokens := float64(usage.PromptTokens)
	completionTokens := float64(usage.CompletionTokens)
	promptCacheReadTokens := float64(usage.PromptTokensDetails.CachedTokens)

	value := (cost -
		totalPromptTokens*quotaPrice +
		promptCacheReadTokens*(quotaPrice-promptCacheReadPrice) -
		completionTokens*completionPrice) /
		(promptCacheCreatePrice - quotaPrice)
	quota, clamp := common.QuotaRoundChecked(value)
	if clamp != nil {
		return -1
	}
	return quota
}

func PostAudioConsumeQuota(ctx *gin.Context, relayInfo *relaycommon.RelayInfo, usage *dto.Usage, extraContent string) {

	var tieredUsedVars map[string]bool
	if snap := relayInfo.TieredBillingSnapshot; snap != nil {
		tieredUsedVars = billingexpr.UsedVars(snap.ExprString)
	}
	var tieredResult *billingexpr.TieredResult
	audioTieredParams, audioTieredNormalizations := BuildTieredTokenParamsWithNormalization(usage, false, tieredUsedVars)
	tieredOk, tieredQuota, tieredRes := TryTieredSettle(relayInfo, audioTieredParams)
	if tieredOk {
		tieredResult = tieredRes
	}

	useTimeSeconds := time.Now().Unix() - relayInfo.StartTime.Unix()
	textInputTokens := usage.PromptTokensDetails.TextTokens
	textOutTokens := usage.CompletionTokenDetails.TextTokens

	audioInputTokens := usage.PromptTokensDetails.AudioTokens
	audioOutTokens := usage.CompletionTokenDetails.AudioTokens
	// eflow: 阿里 qwen-omni 视频 token，按 ModelRatio（与文本同价）计费
	videoInputTokens := usage.PromptTokensDetails.VideoTokens

	tokenName := ctx.GetString("token_name")
	completionRatio := decimal.NewFromFloat(ratio_setting.GetCompletionRatio(relayInfo.OriginModelName))
	audioRatio := decimal.NewFromFloat(ratio_setting.GetAudioRatio(relayInfo.OriginModelName))
	audioCompletionRatio := decimal.NewFromFloat(ratio_setting.GetAudioCompletionRatio(relayInfo.OriginModelName))

	modelRatio := relayInfo.PriceData.ModelRatio
	groupRatio := relayInfo.PriceData.GroupRatioInfo.GroupRatio
	modelPrice := relayInfo.PriceData.ModelPrice
	usePrice := relayInfo.PriceData.UsePrice

	quotaInfo := QuotaInfo{
		InputDetails: TokenDetails{
			TextTokens:  textInputTokens,
			AudioTokens: audioInputTokens,
			VideoTokens: videoInputTokens,
		},
		OutputDetails: TokenDetails{
			TextTokens:  textOutTokens,
			AudioTokens: audioOutTokens,
		},
		ModelName: relayInfo.OriginModelName,
		UsePrice:  usePrice,
		// eflow: 上游原样漏填 ModelPrice，按次计费的音频请求一直按 0 扣费。
		ModelPrice: modelPrice,
		ModelRatio: modelRatio,
		GroupRatio: groupRatio,
	}

	quota, audioBreakdown := calculateAudioQuotaWithBreakdown(quotaInfo)
	if tieredOk {
		quota = tieredQuota
	}

	totalTokens := usage.TotalTokens
	logContent, logParts := audioRatioLogContent(usePrice, modelRatio, completionRatio.InexactFloat64(),
		audioRatio.InexactFloat64(), audioCompletionRatio.InexactFloat64(), modelPrice, groupRatio)

	// record all the consume log even if quota is 0
	if totalTokens == 0 {
		// in this case, must be some error happened
		// we cannot just return, because we may have to return the pre-consumed quota
		quota = 0
		logContent += "（可能是上游超时）"
		logParts = append(logParts, common.NewMessage("Possibly an upstream timeout"))
		logger.LogError(ctx, fmt.Sprintf("total tokens is 0, cannot consume quota, userId %d, channelId %d, "+
			"tokenId %d, model %s， pre-consumed quota %d", relayInfo.UserId, relayInfo.ChannelId, relayInfo.TokenId, relayInfo.OriginModelName, relayInfo.FinalPreConsumedQuota))
	}

	settlement := settleUsage(ctx, relayInfo, quota, totalTokens != 0)
	if settlement.Failed {
		part := settlement.logPart()
		logContent += "，" + part.Text
		logParts = append(logParts, part.Message)
	}

	logModel := relayInfo.OriginModelName
	if extraContent != "" {
		logContent += ", " + extraContent
		// 附加正文是未结构化的原文，整条日志只显示 content。
		logParts = nil
	}
	other := GenerateAudioOtherInfo(ctx, relayInfo, usage, modelRatio, groupRatio,
		completionRatio.InexactFloat64(), audioRatio.InexactFloat64(), audioCompletionRatio.InexactFloat64(), modelPrice, relayInfo.PriceData.GroupRatioInfo.GroupSpecialRatio)
	if tieredResult != nil {
		InjectTieredBillingInfo(other, relayInfo, tieredResult)
	}
	settlement.attachAdminInfo(other)
	billingbreakdown.Attach(other, settlement.breakdown(settledAudioBreakdown(ctx, relayInfo, audioBreakdown, tieredOk, tieredResult, audioTieredParams, audioTieredNormalizations, relayInfo.OriginModelName, quota, totalTokens == 0), groupRatio))
	model.RecordConsumeLog(ctx, relayInfo.UserId, model.RecordConsumeLogParams{
		ChannelId:        relayInfo.ChannelId,
		PromptTokens:     usage.PromptTokens,
		CompletionTokens: usage.CompletionTokens,
		ModelName:        logModel,
		TokenName:        tokenName,
		Quota:            settlement.Charged,
		Content:          logContent,
		ContentParts:     logParts,
		TokenId:          relayInfo.TokenId,
		UseTimeSeconds:   int(useTimeSeconds),
		IsStream:         relayInfo.IsStream,
		Group:            relayInfo.UsingGroup,
		Other:            other,
	})
	gopool.Go(func() {
		perfmetrics.RecordRelaySample(relayInfo, true, int64(usage.CompletionTokens))
	})
}

func PreConsumeTokenQuota(relayInfo *relaycommon.RelayInfo, quota int) error {
	if quota < 0 {
		return errors.New("quota 不能为负数！")
	}
	if relayInfo.IsPlayground {
		return nil
	}
	reserved, err := model.TryReserveTokenQuota(relayInfo.TokenId, relayInfo.TokenKey, quota, relayInfo.TokenUnlimited)
	if err != nil {
		return err
	}
	if !reserved {
		remainQuota := 0
		if token, tokenErr := model.GetTokenByKey(relayInfo.TokenKey, false); tokenErr == nil && token != nil {
			remainQuota = token.RemainQuota
		}
		return fmt.Errorf("token quota is not enough, token remain quota: %s, need quota: %s", logger.FormatQuota(remainQuota), logger.FormatQuota(quota))
	}
	return nil
}

func PostConsumeQuota(relayInfo *relaycommon.RelayInfo, quota int, preConsumedQuota int, sendEmail bool) (err error) {
	if relayInfo == nil {
		return errors.New("relay info is nil")
	}

	tokenID := relayInfo.TokenId
	if relayInfo.IsPlayground {
		tokenID = 0
	}
	if err = model.AdjustBillingQuotaAtomic(model.BillingQuotaAdjustment{
		UserID:   relayInfo.UserId,
		TokenID:  tokenID,
		TokenKey: relayInfo.TokenKey,
		Delta:    quota,
	}); err != nil {
		return err
	}

	if sendEmail {
		if (quota + preConsumedQuota) != 0 {
			checkAndSendQuotaNotify(relayInfo)
		}
	}

	return nil
}

func checkAndSendQuotaNotify(relayInfo *relaycommon.RelayInfo) {
	quotaSettings := common.GetUserQuotaSettings()
	gopool.Go(func() {
		userSetting := relayInfo.UserSetting
		threshold := quotaSettings.QuotaRemindThreshold
		if userSetting.QuotaWarningThreshold != 0 {
			threshold = int(userSetting.QuotaWarningThreshold)
		}

		checkAndSendTokenQuotaNotify(relayInfo)

		// eflow: notify once per crossing instead of on every request below
		// the threshold (service/quota_warning_once.go).
		if threshold <= 0 {
			return
		}
		balance, err := model.GetSettledUserQuota(relayInfo.UserId)
		if err != nil {
			common.SysError("failed to read settled balance for quota warning")
			return
		}
		if claimQuotaWarning(walletQuotaWarnedKey(relayInfo.UserId), balance < threshold) {
			// 通知按收件人保存的语言渲染，未保存时用 DEFAULT_LANGUAGE（移植上游 128089fa7）。
			lang := userSetting.Language
			prompt := i18n.Translate(lang, i18n.MsgNotifyQuotaLowTitle)
			topUpLink := PaymentReturnURL("/console/topup")
			remaining := logger.FormatQuota(balance)

			// 根据通知方式生成不同的内容格式
			var content string

			notifyType := userSetting.NotifyType
			if notifyType == "" {
				notifyType = dto.NotifyTypeEmail
			}

			if notifyType == dto.NotifyTypeEmail {
				prompt, content = RenderQuotaWarningEmail(common.SystemNameOrDefault(), remaining, topUpLink)
			} else if notifyType == dto.NotifyTypeBark {
				// Bark推送使用简短文本，不支持HTML
				content = i18n.Translate(lang, i18n.MsgNotifyQuotaLowBark, map[string]any{"Prompt": prompt, "Quota": remaining})
			} else if notifyType == dto.NotifyTypeGotify {
				content = i18n.Translate(lang, i18n.MsgNotifyQuotaLowGotify, map[string]any{"Prompt": prompt, "Quota": remaining})
			} else {
				// Webhook 等渠道保留原 HTML 内容格式。
				content = i18n.Translate(lang, i18n.MsgNotifyQuotaLowEmail, map[string]any{"Prompt": prompt, "Quota": remaining, "Link": topUpLink})
			}

			err := NotifyUser(relayInfo.UserId, relayInfo.UserEmail, relayInfo.UserSetting, dto.NewNotify(dto.NotifyTypeQuotaExceed, prompt, content, nil))
			if err != nil {
				// Not sent (rate limit or delivery failure): a later request retries.
				releaseQuotaWarning(walletQuotaWarnedKey(relayInfo.UserId))
				common.SysError(fmt.Sprintf("failed to send quota notify to user %d: %s", relayInfo.UserId, err.Error()))
			}
		}
	})
}

// tokenQuotaWarningLine returns the remaining quota below which a limited token
// warns, from the user's percentage and fixed-amount settings; either one
// triggers. ok is false when the warning is off.
func tokenQuotaWarningLine(setting dto.UserSetting, total int) (line int, ok bool) {
	if setting.TokenQuotaWarningDisabled {
		return 0, false
	}
	percent := dto.DefaultTokenQuotaWarningPercent
	if setting.TokenQuotaWarningPercent != nil {
		percent = *setting.TokenQuotaWarningPercent
	}
	if percent > 0 && total > 0 {
		line = int(float64(total) * percent / 100)
	}
	if setting.TokenQuotaWarningAmount > line {
		line = setting.TokenQuotaWarningAmount
	}
	return line, line > 0
}

// checkAndSendTokenQuotaNotify warns once when a limited API key's remaining
// quota falls below the user's warning line. Runs on the notify goroutine.
func checkAndSendTokenQuotaNotify(relayInfo *relaycommon.RelayInfo) {
	if relayInfo.TokenUnlimited || relayInfo.IsPlayground || relayInfo.TokenId <= 0 || relayInfo.TokenKey == "" {
		return
	}
	token, err := model.GetTokenByKey(relayInfo.TokenKey, false)
	if err != nil || token == nil || token.UnlimitedQuota {
		return
	}
	total := token.RemainQuota + token.UsedQuota
	line, ok := tokenQuotaWarningLine(relayInfo.UserSetting, total)
	key := tokenQuotaWarnedKey(token.Id)
	if !claimQuotaWarning(key, ok && token.RemainQuota < line) {
		return
	}

	userSetting := relayInfo.UserSetting
	notifyType := userSetting.NotifyType
	if notifyType == "" {
		notifyType = dto.NotifyTypeEmail
	}
	keysURL := strings.TrimRight(system_setting.GetServerAddress(), "/") + "/keys"
	remaining, totalText := logger.FormatQuota(token.RemainQuota), logger.FormatQuota(total)
	lang := userSetting.Language
	prompt := i18n.Translate(lang, i18n.MsgNotifyTokenQuotaLowTitle)
	params := map[string]any{"Name": token.Name, "Remaining": remaining, "Total": totalText, "Link": keysURL}
	var content string
	switch notifyType {
	case dto.NotifyTypeEmail:
		prompt, content = RenderTokenQuotaWarningEmail(common.SystemNameOrDefault(), token.Name, remaining, totalText, keysURL)
	case dto.NotifyTypeBark, dto.NotifyTypeGotify:
		content = i18n.Translate(lang, i18n.MsgNotifyTokenQuotaLowShort, params)
	default:
		content = i18n.Translate(lang, i18n.MsgNotifyTokenQuotaLowWebhook, params)
	}
	if err := NotifyUser(relayInfo.UserId, relayInfo.UserEmail, userSetting, dto.NewNotify(dto.NotifyTypeTokenQuotaLow, prompt, content, nil)); err != nil {
		releaseQuotaWarning(key)
		common.SysError(fmt.Sprintf("failed to send token quota notify to user %d token %d: %s", relayInfo.UserId, token.Id, err.Error()))
	}
}
