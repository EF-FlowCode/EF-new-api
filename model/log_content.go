package model

import (
	"maps"
	"strings"

	"eflow.local/new-api/common"
)

// eflow: 日志正文按查看者语言显示（对应上游 #7712 的 content_parts）。
//
// 新日志在 other.content_parts 里另存一份语言无关的正文：英文原文 key + 参数
// （common.Message，key 就是控制台语言文件的 key），控制台按查看者的界面语言渲染。
// content 列照旧写原来的中文文本、格式不变：使用明细导出、充值明细（按中文前缀和
// “额度”文本解析，见 log_export_recharge.go）、退款记录和脚本都读它。
// 历史日志没有 content_parts，控制台照旧显示 content。不改表结构，不回填、不改写旧行。

// LogOtherContentPartsKey 是 logs.other 里结构化正文的字段名（与上游一致）。
const LogOtherContentPartsKey = "content_parts"

// LogContentPart 是日志正文的一段：Text 写进 content 列，Message 存进 other.content_parts。
type LogContentPart struct {
	Text    string
	Message *common.Message
}

// LogPart 构造一段正文：text 是写进 content 列的原文，key / params 是它的控制台消息。
func LogPart(text string, key string, params ...map[string]any) LogContentPart {
	return LogContentPart{Text: text, Message: common.NewMessage(key, params...)}
}

// JoinLogContent 把各段正文的 Text 用 sep 连成 content 列文本，并取出结构化正文。
// 任何一段没有 Message（例如上游返回的原文）时不存结构化正文，控制台显示 content。
func JoinLogContent(parts []LogContentPart, sep string) (string, []*common.Message) {
	texts := make([]string, 0, len(parts))
	messages := make([]*common.Message, 0, len(parts))
	for _, part := range parts {
		texts = append(texts, part.Text)
		messages = append(messages, part.Message)
	}
	return strings.Join(texts, sep), ContentPartsOf(messages)
}

// ContentPartsOf 返回可以存进 other.content_parts 的结构化正文：有任何一段缺失时返回 nil。
func ContentPartsOf(messages []*common.Message) []*common.Message {
	if len(messages) == 0 {
		return nil
	}
	for _, message := range messages {
		if message == nil || message.Key == "" {
			return nil
		}
	}
	return messages
}

// withContentParts 返回带 content_parts 的 other 副本，不改调用方的 map；parts 为空时原样返回。
func withContentParts(other map[string]any, parts []*common.Message) map[string]any {
	parts = ContentPartsOf(parts)
	if len(parts) == 0 {
		return other
	}
	result := make(map[string]any, len(other)+1)
	maps.Copy(result, other)
	result[LogOtherContentPartsKey] = parts
	return result
}
