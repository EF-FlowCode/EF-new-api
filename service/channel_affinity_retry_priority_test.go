package service

import (
	"fmt"
	"net/http/httptest"
	"strconv"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"eflow.local/new-api/setting"
	"eflow.local/new-api/setting/operation_setting"
	"eflow.local/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An affinity hit consumes the first attempt without visiting a normal
// priority tier, so the first fallback must start at the highest priority.
func TestChannelAffinityRetryStartsAtHighestPriority(t *testing.T) {
	originalAutoGroup := setting.GetAutoGroupPolicy()
	originalFailure := operation_setting.GetChannelFailurePolicy()
	originalDB := model.DB
	originalMemoryCache := common.MemoryCacheEnabled
	originalUsableGroups := setting.UserUsableGroups2JSONString()
	originalGroupRatio := ratio_setting.GroupRatio2JSONString()
	t.Cleanup(func() {
		require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(originalUsableGroups))
		require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(originalGroupRatio))
		require.NoError(t, setting.UpdateAutoGroupPolicy(map[string]string{
			"AutoGroups":          mustJSON(t, originalAutoGroup.Groups),
			"DefaultUseAutoGroup": strconv.FormatBool(originalAutoGroup.DefaultUseAutoGroup),
		}))
		require.NoError(t, operation_setting.UpdateChannelFailurePolicy(map[string]string{
			"AutomaticDisableChannelEnabled": strconv.FormatBool(originalFailure.AutomaticDisableChannelEnabled),
			"RetryTimes":                     strconv.Itoa(originalFailure.RetryTimes),
		}))
		model.DB = originalDB
		common.MemoryCacheEnabled = originalMemoryCache
		model.InitChannelCache()
	})

	require.NoError(t, setting.UpdateUserUsableGroupsByJSONString(`{"default":"Default","vip":"VIP","empty":"Empty"}`))
	require.NoError(t, ratio_setting.UpdateGroupRatioByJSONString(`{"default":1,"vip":1,"empty":1}`))
	db := testdb.OpenMySQL8(t, &model.Channel{}, &model.Ability{})
	model.DB = db
	const modelName = "affinity-retry-test"
	for _, spec := range []struct {
		id       int
		priority int64
		group    string
	}{{24, 4, "default"}, {27, 3, "default"}, {30, 2, "default"}, {34, 4, "vip"}, {37, 3, "vip"}} {
		channel := model.Channel{
			Id: spec.id, Name: fmt.Sprintf("channel-%d", spec.id), Type: constant.ChannelTypeOpenAI,
			Key: "test-only", Status: common.ChannelStatusEnabled, Models: modelName, Group: spec.group,
			Priority: common.GetPointer(spec.priority), Weight: common.GetPointer(uint(1)),
		}
		require.NoError(t, db.Create(&channel).Error)
		require.NoError(t, channel.AddAbilities(db))
	}

	for _, cached := range []bool{false, true} {
		common.MemoryCacheEnabled = cached
		model.InitChannelCache()
		for _, tc := range []struct {
			name       string
			binding    int
			retries    int
			autoGroups []string
			crossGroup bool
			want       []int
		}{
			{name: "ordinary routing", retries: 2, want: []int{24, 27, 30}},
			{name: "affinity hit", binding: 27, retries: 2, want: []int{27, 24, 30}},
			{name: "one retry", binding: 27, retries: 1, want: []int{27, 24}},
			{name: "auto group", binding: 27, retries: 1, autoGroups: []string{"default", "vip"}, want: []int{27, 24}},
			{name: "cross group", binding: 27, retries: 1, autoGroups: []string{"default", "vip"}, crossGroup: true, want: []int{27, 24, 34, 37}},
			{name: "skip empty group", binding: 27, retries: 1, autoGroups: []string{"empty", "default"}, want: []int{27, 24, 30}},
		} {
			t.Run(fmt.Sprintf("cache=%t/%s", cached, tc.name), func(t *testing.T) {
				require.NoError(t, operation_setting.UpdateChannelFailurePolicy(map[string]string{
					"AutomaticDisableChannelEnabled": "false",
					"RetryTimes":                     strconv.Itoa(tc.retries),
				}))
				groups := tc.autoGroups
				if groups == nil {
					groups = []string{"default"}
				}
				require.NoError(t, setting.UpdateAutoGroupPolicy(map[string]string{"AutoGroups": mustJSON(t, groups)}))

				c, _ := gin.CreateTestContext(httptest.NewRecorder())
				c.Request = httptest.NewRequest("POST", "/v1/chat/completions", nil)
				common.SetContextKey(c, constant.ContextKeyUserGroup, "default")
				group := "default"
				if tc.autoGroups != nil {
					group = "auto"
					common.SetContextKey(c, constant.ContextKeyTokenCrossGroupRetry, tc.crossGroup)
				}
				policy := GetOrCreateRelayRuntimePolicy(c)

				var attempts []int
				appendUsed := func(id int) {
					attempts = append(attempts, id)
					c.Set("use_channel", append(c.GetStringSlice("use_channel"), strconv.Itoa(id)))
				}
				if tc.binding != 0 {
					// Mirrors the distributor: the pinned channel serves attempt 0.
					setChannelAffinityContext(c, channelAffinityMeta{RuleName: "rule", UsingGroup: group, ModelName: modelName})
					MarkChannelAffinityUsed(c, "default", tc.binding)
					appendUsed(tc.binding)
				} else {
					channel, _, err := CacheGetRandomSatisfiedChannelWithPolicy(&RetryParam{Ctx: c, TokenGroup: group, ModelName: modelName}, policy)
					require.NoError(t, err)
					require.NotNil(t, channel)
					appendUsed(channel.Id)
				}

				retry := &RetryParam{Ctx: c, TokenGroup: group, ModelName: modelName, Retry: common.GetPointer(1)}
				for ; retry.GetRetry() <= policy.ChannelFailurePolicy.RetryTimes; retry.IncreaseRetry() {
					channel, _, err := CacheGetRandomSatisfiedChannelWithPolicy(retry, policy)
					if channel == nil || err != nil {
						break
					}
					appendUsed(channel.Id)
					require.LessOrEqual(t, len(attempts), len(tc.want), "retry budget must not increase")
				}
				assert.Equal(t, tc.want, attempts)
			})
		}
	}
}
