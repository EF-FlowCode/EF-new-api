package types

import (
	"encoding/json"
	"fmt"
	"math"
)

// https://docs.claude.com/en/docs/build-with-claude/prompt-caching#1-hour-cache-duration
const ClaudeCacheCreation1hMultiplier = 6 / 3.75

type GroupRatioInfo struct {
	GroupRatio        float64
	GroupSpecialRatio float64
	HasSpecialRatio   bool
}

type PriceData struct {
	TaskRuleSnapshot         json.RawMessage `json:"-"`
	FreeModel                bool
	ModelPrice               float64
	ModelRatio               float64
	CompletionRatio          float64
	CacheRatio               float64
	CacheCreationRatio       float64
	CacheCreation5mRatio     float64
	CacheCreation1hRatio     float64
	ImageRatio               float64
	AudioRatio               float64
	AudioCompletionRatio     float64
	OtherRatios              map[string]float64
	UsePrice                 bool
	TaskFixedTotal           bool `json:"-"` // Task expression already evaluated the complete price.
	TaskModelRatioConfigured bool `json:"-"` // Capture lookup success with the price, including explicit zero.
	Quota                    int  // 按次计费的最终额度（MJ / Task）
	QuotaToPreConsume        int  // 按量计费的预消耗额度
	// eflow: the pre-consume amount a request needs to be accepted. It is
	// lower than QuotaToPreConsume only when that one carries the default
	// output estimate (PRE_CONSUME_DEFAULT_OUTPUT_TOKENS); a balance between
	// the two reserves what is available instead of rejecting.
	QuotaToPreConsumeFloor int
	GroupRatioInfo         GroupRatioInfo
	// eflow: 任务插件提交的计费明细来源：价格规则算出的基础额度（已含分组倍率）与随后相乘的
	// 任务参数倍率（TaskPluginQuota 的输入）。TaskBaseQuotaSet 为 false 表示不是这条路径。
	TaskBaseQuota    int                `json:"-"`
	TaskBaseQuotaSet bool               `json:"-"`
	TaskQuotaRatios  map[string]float64 `json:"-"`
}

func (p *PriceData) AddOtherRatio(key string, ratio float64) {
	if !(ratio > 0) || math.IsInf(ratio, 0) {
		return
	}
	if p.OtherRatios == nil {
		p.OtherRatios = make(map[string]float64)
	}
	p.OtherRatios[key] = ratio
}

func (p *PriceData) ApplyOtherRatiosToFloat(value float64) float64 {
	for _, ratio := range p.OtherRatios {
		if ratio > 0 && !math.IsInf(ratio, 0) && ratio != 1 {
			value *= ratio
		}
	}
	return value
}

func (p *PriceData) ToSetting() string {
	return fmt.Sprintf("ModelPrice: %f, ModelRatio: %f, CompletionRatio: %f, CacheRatio: %f, GroupRatio: %f, UsePrice: %t, CacheCreationRatio: %f, CacheCreation5mRatio: %f, CacheCreation1hRatio: %f, QuotaToPreConsume: %d, ImageRatio: %f, AudioRatio: %f, AudioCompletionRatio: %f", p.ModelPrice, p.ModelRatio, p.CompletionRatio, p.CacheRatio, p.GroupRatioInfo.GroupRatio, p.UsePrice, p.CacheCreationRatio, p.CacheCreation5mRatio, p.CacheCreation1hRatio, p.QuotaToPreConsume, p.ImageRatio, p.AudioRatio, p.AudioCompletionRatio)
}
