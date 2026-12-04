package service

import (
	"errors"
	"strconv"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/logger"
	"eflow.local/new-api/model"
	"github.com/gin-gonic/gin"
)

type RetryParam struct {
	Ctx          *gin.Context
	TokenGroup   string
	ModelName    string
	RequestPath  string
	Retry        *int
	resetNextTry bool
}

func (p *RetryParam) GetRetry() int {
	if p.Retry == nil {
		return 0
	}
	return *p.Retry
}

func (p *RetryParam) SetRetry(retry int) {
	p.Retry = &retry
}

func (p *RetryParam) IncreaseRetry() {
	if p.resetNextTry {
		p.resetNextTry = false
		return
	}
	if p.Retry == nil {
		p.Retry = new(int)
	}
	*p.Retry++
}

func (p *RetryParam) ResetRetryNextTry() {
	p.resetNextTry = true
}

// CacheGetRandomSatisfiedChannel uses current runtime policies for legacy
// callers outside a request-scoped relay flow.
func CacheGetRandomSatisfiedChannel(param *RetryParam) (*model.Channel, string, error) {
	return CacheGetRandomSatisfiedChannelWithPolicy(param, CurrentRelayRuntimePolicy())
}

// CacheGetRandomSatisfiedChannelWithPolicy tries to get a random channel that
// satisfies the requirements while retaining one policy version.
// 尝试获取一个满足要求的随机渠道。
//
// For "auto" tokenGroup with cross-group Retry enabled:
// 对于启用了跨分组重试的 "auto" tokenGroup：
//
//   - Each group will exhaust all its priorities before moving to the next group.
//     每个分组会用完所有优先级后才会切换到下一个分组。
//
//   - Uses ContextKeyAutoGroupIndex to track current group index.
//     使用 ContextKeyAutoGroupIndex 跟踪当前分组索引。
//
//   - Uses ContextKeyAutoGroupRetryIndex to track the global Retry count when current group started.
//     使用 ContextKeyAutoGroupRetryIndex 跟踪当前分组开始时的全局重试次数。
//
//   - priorityRetry = Retry - startRetryIndex, represents the priority level within current group.
//     priorityRetry = Retry - startRetryIndex，表示当前分组内的优先级级别。
//
//   - When GetRandomSatisfiedChannel returns nil (priorities exhausted), moves to next group.
//     当 GetRandomSatisfiedChannel 返回 nil（优先级用完）时，切换到下一个分组。
//
// Example flow (2 groups, each with 2 priorities, RetryTimes=3):
// 示例流程（2个分组，每个有2个优先级，RetryTimes=3）：
//
//	Retry=0: GroupA, priority0 (startRetryIndex=0, priorityRetry=0)
//	         分组A, 优先级0
//
//	Retry=1: GroupA, priority1 (startRetryIndex=0, priorityRetry=1)
//	         分组A, 优先级1
//
//	Retry=2: GroupA exhausted → GroupB, priority0 (startRetryIndex=2, priorityRetry=0)
//	         分组A用完 → 分组B, 优先级0
//
//	Retry=3: GroupB, priority1 (startRetryIndex=2, priorityRetry=1)
//	         分组B, 优先级1
func CacheGetRandomSatisfiedChannelWithPolicy(param *RetryParam, runtimePolicy RelayRuntimePolicy) (*model.Channel, string, error) {
	var channel *model.Channel
	var err error
	routingModel := param.ModelName
	var filters []func(*model.Channel) bool
	if route := TaskPublicRoute(param.Ctx); route != nil {
		routingModel = route.RoutingModel
		filters = append(filters, func(ch *model.Channel) bool { return AllowsTaskPublicChannel(param.Ctx, ch) })
	}
	// eflow: a retry never re-selects a channel this request already tried.
	exclude := triedChannelIDs(param.Ctx)
	exhausted := false
	autoGroupPolicy := runtimePolicy.AutoGroupPolicy
	channelFailurePolicy := runtimePolicy.ChannelFailurePolicy
	selectGroup := param.TokenGroup
	userGroup := common.GetContextKeyString(param.Ctx, constant.ContextKeyUserGroup)
	affinityRetryOffset := param.Ctx.GetInt(ginKeyChannelAffinityRetryOffset)
	additionalTiers, _ := common.GetContextKey(param.Ctx, constant.ContextKeyUserAdditionalCustomerTiers)
	userAdditionalTiers, _ := additionalTiers.([]string)

	if param.TokenGroup == "auto" {
		if len(autoGroupPolicy.Groups) == 0 {
			return nil, selectGroup, errors.New("auto groups is not enabled")
		}
		autoGroups := getUserAutoGroupFromConfiguredGroups(userGroup, userAdditionalTiers, autoGroupPolicy.Groups)

		// startGroupIndex: the group index to start searching from
		// startGroupIndex: 开始搜索的分组索引
		startGroupIndex := 0
		crossGroupRetry := common.GetContextKeyBool(param.Ctx, constant.ContextKeyTokenCrossGroupRetry)

		if lastGroupIndex, exists := common.GetContextKey(param.Ctx, constant.ContextKeyAutoGroupIndex); exists {
			if idx, ok := lastGroupIndex.(int); ok {
				startGroupIndex = idx
			}
		}

		for i := startGroupIndex; i < len(autoGroups); i++ {
			autoGroup := autoGroups[i]
			// Calculate priorityRetry for current group
			// 计算当前分组的 priorityRetry
			groupRetry := param.GetRetry()
			// A new group starts from its highest priority without the affinity offset.
			// 切换到新分组时从最高优先级开始，且不再扣除亲和占用的那次尝试
			if i > startGroupIndex {
				groupRetry = 0
			}
			priorityRetry := max(groupRetry-affinityRetryOffset, 0)
			logger.LogDebug(param.Ctx, "Auto selecting group: %s, priorityRetry: %d", autoGroup, priorityRetry)

			var groupErr error
			channel, groupErr = model.GetRandomSatisfiedChannelForRequestExcluding(autoGroup, routingModel, priorityRetry, param.RequestPath, exclude, filters...)
			if errors.Is(groupErr, model.ErrChannelsExhausted) {
				exhausted = true
			}
			if channel == nil {
				// Current group has no available channel for this model, try next group
				// 当前分组没有该模型的可用渠道，尝试下一个分组
				logger.LogDebug(param.Ctx, "No available channel in group %s for model %s at priorityRetry %d, trying next group", autoGroup, param.ModelName, priorityRetry)
				// 重置状态以尝试下一个分组
				common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroupIndex, i+1)
				common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroupRetryIndex, 0)
				// Reset retry counter so outer loop can continue for next group
				// 重置重试计数器，以便外层循环可以为下一个分组继续
				param.SetRetry(0)
				affinityRetryOffset = 0
				param.Ctx.Set(ginKeyChannelAffinityRetryOffset, 0)
				continue
			}
			common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroup, autoGroup)
			selectGroup = autoGroup
			logger.LogDebug(param.Ctx, "Auto selected group: %s", autoGroup)

			// Prepare state for next retry
			// 为下一次重试准备状态
			if crossGroupRetry && groupRetry >= channelFailurePolicy.RetryTimes {
				// Current group has exhausted all retries, prepare to switch to next group
				// This request still uses current group, but next retry will use next group
				// 当前分组已用完所有重试次数，准备切换到下一个分组
				// 本次请求仍使用当前分组，但下次重试将使用下一个分组
				logger.LogDebug(param.Ctx, "Current group %s retries exhausted (groupRetry=%d >= RetryTimes=%d), preparing switch to next group for next retry", autoGroup, groupRetry, channelFailurePolicy.RetryTimes)
				common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroupIndex, i+1)
				// Reset retry counter so outer loop can continue for next group
				// 重置重试计数器，以便外层循环可以为下一个分组继续
				param.SetRetry(0)
				param.ResetRetryNextTry()
				param.Ctx.Set(ginKeyChannelAffinityRetryOffset, 0)
			} else {
				// Stay in current group, save current state
				// 保持在当前分组，保存当前状态
				common.SetContextKey(param.Ctx, constant.ContextKeyAutoGroupIndex, i)
			}
			break
		}
	} else {
		channel, err = model.GetRandomSatisfiedChannelForRequestExcluding(param.TokenGroup, routingModel, max(param.GetRetry()-affinityRetryOffset, 0), param.RequestPath, exclude, filters...)
		if err != nil {
			return nil, param.TokenGroup, err
		}
	}
	if channel == nil && exhausted {
		return nil, selectGroup, model.ErrChannelsExhausted
	}
	return channel, selectGroup, nil
}

// triedChannelIDs returns the channels already attempted by this request.
func triedChannelIDs(c *gin.Context) map[int]struct{} {
	if c == nil {
		return nil
	}
	used := c.GetStringSlice("use_channel")
	if len(used) == 0 {
		return nil
	}
	tried := make(map[int]struct{}, len(used))
	for _, id := range used {
		if channelID, err := strconv.Atoi(id); err == nil {
			tried[channelID] = struct{}{}
		}
	}
	return tried
}
