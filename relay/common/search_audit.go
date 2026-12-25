package common

import (
	"bytes"
	"slices"
	"strings"

	"eflow.local/new-api/dto"
	"github.com/tidwall/gjson"
)

// SearchAudit 记录搜索次数的几种口径，只写进消费日志 admin_info.search_counts 供管理员对比，
// 不参与任何扣费（参考上游 97eef98d8、bce0802e6、d10f11fff）。
type SearchAudit struct {
	upstreamRequests *int64
	callItems        int
	searchItems      int
	geminiQueries    map[string]struct{}
}

func (info *RelayInfo) searchAudit() *SearchAudit {
	if info.SearchAudit == nil {
		info.SearchAudit = &SearchAudit{}
	}
	return info.SearchAudit
}

const responsesWebSearchRequestsPath = "tool_usage.web_search.num_requests"

// ObserveResponsesStreamEvent 统计一个 Responses 流事件。多个事件都带上游次数时以最后一次为准。
func (info *RelayInfo) ObserveResponsesStreamEvent(eventType string, data string) {
	info.observeUpstreamSearchRequests(gjson.Get(data, "response."+responsesWebSearchRequestsPath))
	if eventType == dto.ResponsesOutputTypeItemDone {
		info.observeResponsesOutputItem(gjson.Get(data, "item"))
	}
}

// observeUpstreamSearchRequests 记录上游报告的搜索次数，不是合理的非负整数就不记。
func (info *RelayInfo) observeUpstreamSearchRequests(count gjson.Result) {
	if info == nil || count.Type != gjson.Number || count.Num < 0 || count.Num > 1e9 || count.Num != float64(int64(count.Num)) {
		return
	}
	n := int64(count.Num)
	info.searchAudit().upstreamRequests = &n
}

// observeResponsesOutputItem 统计一个已完成的 web_search_call 输出项。searchItems 只含完成的
// search 动作，open_page、find_in_page 不算；缺状态或动作的按搜索算（与上游的回退口径一致）。
func (info *RelayInfo) observeResponsesOutputItem(item gjson.Result) {
	if info == nil || item.Get("type").Str != dto.BuildInCallWebSearchCall {
		return
	}
	audit := info.searchAudit()
	audit.callItems++
	status := strings.TrimSpace(item.Get("status").Str)
	action := strings.TrimSpace(item.Get("action.type").Str)
	if (status == "" || strings.EqualFold(status, "completed")) && (action == "" || strings.EqualFold(action, "search")) {
		audit.searchItems++
	}
}

// ObserveResponsesSearch 统计一个完整的非流式 Responses 响应。
func (info *RelayInfo) ObserveResponsesSearch(body []byte) {
	info.observeUpstreamSearchRequests(gjson.GetBytes(body, responsesWebSearchRequestsPath))
	if !bytes.Contains(body, []byte(dto.BuildInCallWebSearchCall)) {
		return
	}
	gjson.GetBytes(body, "output").ForEach(func(_, item gjson.Result) bool {
		info.observeResponsesOutputItem(item)
		return true
	})
}

// ObserveGeminiSearch 收集一个 Gemini 响应（或流式的一帧）里的搜索查询，跨帧、跨候选去重。
func (info *RelayInfo) ObserveGeminiSearch(response *dto.GeminiChatResponse) {
	if info == nil || response == nil {
		return
	}
	for _, candidate := range response.Candidates {
		metadata := candidate.GroundingMetadata
		if metadata == nil {
			continue
		}
		for _, query := range slices.Concat(metadata.WebSearchQueries, metadata.ImageSearchQueries) {
			query = strings.TrimSpace(query)
			if query == "" {
				continue
			}
			audit := info.searchAudit()
			if audit.geminiQueries == nil {
				audit.geminiQueries = make(map[string]struct{})
			}
			audit.geminiQueries[query] = struct{}{}
		}
	}
}

// SearchCountsForLog 返回 admin_info.search_counts 的内容；没有发生搜索时返回 nil。
func (info *RelayInfo) SearchCountsForLog() map[string]any {
	if info == nil || info.SearchAudit == nil {
		return nil
	}
	audit := info.SearchAudit
	counts := make(map[string]any)
	if audit.callItems > 0 || (audit.upstreamRequests != nil && *audit.upstreamRequests > 0) {
		localCalls := 0
		if info.ResponsesUsageInfo != nil {
			for _, name := range []string{dto.BuildInToolWebSearch, dto.BuildInToolWebSearchPreview} {
				if tool := info.ResponsesUsageInfo.BuiltInTools[name]; tool != nil {
					localCalls += tool.CallCount
				}
			}
		}
		responses := map[string]any{
			"local_calls":       localCalls,        // 本站计费使用的次数
			"call_items":        audit.callItems,   // 全部 web_search_call 输出项
			"search_call_items": audit.searchItems, // 其中已完成的搜索动作
		}
		if audit.upstreamRequests != nil {
			responses["upstream_requests"] = *audit.upstreamRequests
		}
		counts["responses_web_search"] = responses
	}
	if n := len(audit.geminiQueries); n > 0 {
		// Gemini 3 起按去重查询数收费，2.5 及更早按带搜索的请求收费，两种都留。
		counts["gemini_google_search"] = map[string]any{"unique_queries": n, "grounded_prompts": 1}
	}
	if len(counts) == 0 {
		return nil
	}
	return counts
}
