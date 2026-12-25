package claude

import (
	"time"

	"eflow.local/new-api/dto"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/relay/helper"
)

// eflow 自加（参照上游 b69778632 的 OpenAI 口径）：Claude 流首字时间只在第一个真正带输出的
// 事件记录。message_start、ping、空 text/thinking 的 content_block_start、只有 signature 的
// delta、message_delta（usage / stop_reason）都不算。

func HasClaudeStreamOutput(data string) bool { return helper.HasClaudeStreamOutput(data) }

// 只保留协议枚举。stream_status 对日志所有者可见，不透传任意上游字符串。
func observeClaudeEvent(t *relaycommon.StreamTerminal, event *dto.ClaudeResponse, data string) {
	switch event.Type {
	case "message_start", "content_block_start", "content_block_delta", "content_block_stop",
		"message_delta", "message_stop", "ping", "error":
		t.LastEvent = event.Type
	default:
		t.LastEvent = "other"
	}
	if event.Type == "message_stop" {
		t.MarkCompleted()
	}

	reason := event.StopReason
	if event.Delta != nil && event.Delta.StopReason != nil && *event.Delta.StopReason != "" {
		reason = *event.Delta.StopReason
	}
	switch reason {
	case "":
	case "end_turn", "max_tokens", "stop_sequence", "tool_use", "pause_turn", "refusal", "model_context_window_exceeded":
		t.StopReason = reason
	default:
		t.StopReason = "other"
	}

	// 高频 delta 复用已解析的 DTO，避免逐 token 二次解码。引用等扩展字段沿用首字判定。
	switch event.Type {
	case "content_block_delta":
		d := event.Delta
		if d != nil && (d.GetText() != "" || (d.Thinking != nil && *d.Thinking != "") ||
			(d.PartialJson != nil && *d.PartialJson != "")) {
			t.LastOutput = time.Now()
			return
		}
	case "content_block_start":
	default:
		return
	}
	if HasClaudeStreamOutput(data) {
		t.LastOutput = time.Now()
	}
}
