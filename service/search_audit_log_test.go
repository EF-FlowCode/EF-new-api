package service

import (
	"encoding/json"
	"testing"
	"time"

	"eflow.local/new-api/dto"
	"eflow.local/new-api/model"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/types"

	"github.com/stretchr/testify/require"
)

// eflow: 搜索次数对比只进 admin_info：扣费与不记录时完全相同，普通用户读不到。
func TestSearchCountsAreAdminOnlyAndDoNotChangeCharge(t *testing.T) {
	truncate(t)
	require.NoError(t, model.DB.AutoMigrate(&model.QuotaData{}, &model.UsageRefundReceipt{}))
	seedUser(t, 81, 10_000_000)
	seedChannel(t, 81)
	charge := func(observe bool) *model.Log {
		info := &relaycommon.RelayInfo{
			UserId: 81, IsPlayground: true, OriginModelName: "gpt-search", StartTime: time.Now(),
			ChannelMeta: &relaycommon.ChannelMeta{ChannelId: 81},
			PriceData:   types.PriceData{ModelRatio: 1, CompletionRatio: 1, GroupRatioInfo: types.GroupRatioInfo{GroupRatio: 1}},
			ResponsesUsageInfo: &relaycommon.ResponsesUsageInfo{BuiltInTools: map[string]*relaycommon.BuildInToolInfo{
				dto.BuildInToolWebSearch: {CallCount: 2},
			}},
		}
		if observe {
			info.ObserveResponsesSearch([]byte(`{"tool_usage":{"web_search":{"num_requests":9}},"output":[{"type":"web_search_call"},{"type":"web_search_call"}]}`))
			info.ObserveGeminiSearch(&dto.GeminiChatResponse{Candidates: []dto.GeminiChatCandidate{{GroundingMetadata: &dto.GeminiGroundingMetadata{WebSearchQueries: []string{"q"}}}}})
		}
		before := getUserQuota(t, 81)
		PostTextConsumeQuota(breakdownTestContext(), info, &dto.Usage{PromptTokens: 100, CompletionTokens: 50, TotalTokens: 150}, nil)
		log := getLastLog(t)
		require.Equal(t, before-log.Quota, getUserQuota(t, 81))
		return log
	}
	plain, observed := charge(false), charge(true)
	require.Greater(t, plain.Quota, 150, "本地计数的两次搜索照常收费")
	require.Equal(t, plain.Quota, observed.Quota)
	require.Equal(t, plain.Content, observed.Content)
	require.NotContains(t, plain.Other, "search_counts")

	var other map[string]any
	require.NoError(t, json.Unmarshal([]byte(observed.Other), &other))
	counts := other["admin_info"].(map[string]any)["search_counts"].(map[string]any)
	require.Equal(t, map[string]any{"local_calls": 2.0, "call_items": 2.0, "search_call_items": 2.0, "upstream_requests": 9.0}, counts["responses_web_search"])
	require.Equal(t, map[string]any{"unique_queries": 1.0, "grounded_prompts": 1.0}, counts["gemini_google_search"])

	logs, _, err := model.GetUserLogs(81, model.LogTypeConsume, 0, 0, "", "", 0, 10, "", "", "", model.LogSortOptions{})
	require.NoError(t, err)
	require.Len(t, logs, 2)
	for _, log := range logs {
		require.NotContains(t, log.Other, "search_counts")
	}
}
