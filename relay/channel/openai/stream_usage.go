package openai

import (
	"reflect"
	"strings"

	"eflow.local/new-api/common"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/service"
)

// streamUsageCollector 收集 OpenAI Chat 流里每个带有效 usage 的帧。
//
// 规范上 usage 只在最后一帧（stream_options.include_usage），但兼容上游常见两种偏差：
//   - usage 附在倒数第二帧，最后再发一个不带 usage 的空帧；
//   - usage 拆在多帧：前面的帧给 prompt/缓存明细，最后一帧只给 completion。
//
// 原先只看最后一帧，遇到这两种情况要么退回按文本估算（缓存、精确输入全丢），
// 要么丢掉前面帧里的缓存明细（缓存命中按全价输入计）。
//
// 合并规则：最新的有效帧整体为准（新字段自动带上），只有它为 0 的整数字段
// 才用更早帧的非零值补上（反射遍历，新增字段无需维护清单）。代价是后到的 0
// 不能把前面的非零值“更正”为 0，对累计型 usage 这种情况视为漏报。
type streamUsageCollector struct {
	usage *dto.Usage
	frame string // 最近一个有效 usage 帧的原始数据，供渠道后处理读非标准字段
}

func (s *streamUsageCollector) observe(data string) {
	if !strings.Contains(data, `"usage"`) {
		return
	}
	var frame struct {
		Usage *dto.Usage `json:"usage"`
	}
	if err := common.UnmarshalJsonStr(data, &frame); err != nil || !service.ValidUsage(frame.Usage) {
		return
	}
	s.usage = overlayStreamUsage(s.usage, frame.Usage)
	s.frame = data
}

// overlayStreamUsage 以 next 为准，next 中为 0 的整数字段用 prev 的非零值补齐。
func overlayStreamUsage(prev, next *dto.Usage) *dto.Usage {
	merged := *next
	if next.InputTokensDetails != nil {
		details := *next.InputTokensDetails
		merged.InputTokensDetails = &details
	}
	if next.OutputTokensDetails != nil {
		details := *next.OutputTokensDetails
		merged.OutputTokensDetails = &details
	}
	if prev == nil {
		return &merged
	}
	fillZeroInts(reflect.ValueOf(&merged).Elem(), reflect.ValueOf(prev).Elem())
	if sum := merged.PromptTokens + merged.CompletionTokens; merged.TotalTokens < sum {
		merged.TotalTokens = sum
	}
	return &merged
}

// fillZeroInts 递归处理结构体与结构体指针里的整数字段；字符串、接口和
// 不参与 JSON 的字段（BillingUsage 等）保持 dst 原值。
func fillZeroInts(dst, src reflect.Value) {
	t := dst.Type()
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if !field.IsExported() || field.Tag.Get("json") == "-" {
			continue
		}
		d, s := dst.Field(i), src.Field(i)
		switch d.Kind() {
		case reflect.Int, reflect.Int32, reflect.Int64:
			if d.Int() == 0 && s.Int() != 0 {
				d.SetInt(s.Int())
			}
		case reflect.Struct:
			fillZeroInts(d, s)
		case reflect.Ptr:
			if s.IsNil() || s.Elem().Kind() != reflect.Struct {
				continue
			}
			if d.IsNil() {
				clone := reflect.New(s.Elem().Type())
				clone.Elem().Set(s.Elem())
				d.Set(clone)
				continue
			}
			fillZeroInts(d.Elem(), s.Elem())
		}
	}
}

// applyPromptSideUsage 用于流里只拿到输入侧 usage（没有 completion）的情况：
// 输出仍按文本估算，输入与缓存明细改用上游实际值。
func applyPromptSideUsage(estimated, upstream *dto.Usage) {
	estimated.PromptTokens = upstream.PromptTokens
	estimated.PromptTokensDetails = upstream.PromptTokensDetails
	estimated.PromptCacheHitTokens = upstream.PromptCacheHitTokens
	if upstream.InputTokensDetails != nil {
		details := *upstream.InputTokensDetails
		estimated.InputTokensDetails = &details
	}
	estimated.TotalTokens = estimated.PromptTokens + estimated.CompletionTokens
}
