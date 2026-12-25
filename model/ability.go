package model

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"eflow.local/new-api/common"
	"eflow.local/new-api/setting/ratio_setting"

	"github.com/samber/lo"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Ability struct {
	Group     string  `json:"group" gorm:"type:varchar(64);primaryKey;autoIncrement:false"`
	Model     string  `json:"model" gorm:"type:varchar(255);primaryKey;autoIncrement:false"`
	ChannelId int     `json:"channel_id" gorm:"primaryKey;autoIncrement:false;index"`
	Enabled   bool    `json:"enabled"`
	Priority  *int64  `json:"priority" gorm:"bigint;default:0;index"`
	Weight    uint    `json:"weight" gorm:"default:0;index"`
	Tag       *string `json:"tag" gorm:"index"`
}

type AbilityWithChannel struct {
	Ability
	ChannelType int `json:"channel_type"`
}

func GetAllEnableAbilityWithChannels() ([]AbilityWithChannel, error) {
	var abilities []AbilityWithChannel
	err := DB.Table("abilities").
		Select("abilities.*, channels.type as channel_type").
		Joins("join channels on abilities.channel_id = channels.id").
		Where("abilities.enabled = ? AND channels.status = ?", true, common.ChannelStatusEnabled).
		Scan(&abilities).Error
	return abilities, err
}

func GetGroupEnabledModels(group string) []string {
	var models []string
	// Find distinct models
	DB.Table("abilities").Where(commonGroupCol+" = ? and enabled = ?", group, true).Distinct("model").Pluck("model", &models)
	return models
}

func GetEnabledModels() []string {
	var models []string
	// Find distinct models
	DB.Table("abilities").Where("enabled = ?", true).Distinct("model").Pluck("model", &models)
	return models
}

// IsModelConfiguredForGroups 判断这些分组的渠道能力（含已禁用渠道）里是否配置了该模型，
// 原名与路由归一名任一命中即算。选不到渠道时用来区分 404「未配置」与 503「无可用渠道」
// （移植上游 50a976702）。只读查询，不绑请求上下文。
func IsModelConfiguredForGroups(groups []string, modelName string) (bool, error) {
	if len(groups) == 0 || modelName == "" {
		return false, nil
	}
	names := []string{modelName}
	if normalized := ratio_setting.FormatMatchingModelName(modelName); normalized != "" && normalized != modelName {
		names = append(names, normalized)
	}
	var abilities []Ability
	result := DB.Select("channel_id").Where(commonGroupCol+" IN ? AND model IN ?", groups, names).Limit(1).Find(&abilities)
	return len(abilities) > 0, result.Error
}

// GetConfiguredModels returns every model offered by any channel, including
// channels that are currently disabled. Pricing must be ready before an
// administrator re-enables or tests such a channel.
func GetConfiguredModels() []string {
	var models []string
	DB.Table("abilities").Distinct("model").Pluck("model", &models)
	return models
}

func GetAllEnableAbilities() []Ability {
	var abilities []Ability
	DB.Find(&abilities, "enabled = ?", true)
	return abilities
}

func getPriority(group string, model string, retry int) (int, error) {
	if retry < 0 {
		retry = 0
	}

	var priorities []int
	err := DB.Model(&Ability{}).
		Select("DISTINCT(priority)").
		Where(commonGroupCol+" = ? and model = ? and enabled = ?", group, model, true).
		Order("priority DESC").              // 按优先级降序排序
		Pluck("priority", &priorities).Error // Pluck用于将查询的结果直接扫描到一个切片中

	if err != nil {
		// 处理错误
		return 0, err
	}

	if len(priorities) == 0 {
		// 如果没有查询到优先级，则返回错误
		return 0, errors.New("database consistency is broken")
	}

	// 确定要使用的优先级
	var priorityToUse int
	if retry >= len(priorities) {
		// 如果重试次数大于优先级数，则使用最小的优先级
		priorityToUse = priorities[len(priorities)-1]
	} else {
		priorityToUse = priorities[retry]
	}
	return priorityToUse, nil
}

func getChannelQuery(group string, model string, retry int) (*gorm.DB, error) {
	if retry < 0 {
		retry = 0
	}
	maxPrioritySubQuery := DB.Model(&Ability{}).Select("MAX(priority)").Where(commonGroupCol+" = ? and model = ? and enabled = ?", group, model, true)
	channelQuery := DB.Where(commonGroupCol+" = ? and model = ? and enabled = ? and priority = (?)", group, model, true, maxPrioritySubQuery)
	if retry != 0 {
		priority, err := getPriority(group, model, retry)
		if err != nil {
			return nil, err
		} else {
			channelQuery = DB.Where(commonGroupCol+" = ? and model = ? and enabled = ? and priority = ?", group, model, true, priority)
		}
	}

	return channelQuery, nil
}

// GetChannelForRequest is the request-path-aware variant used by relay
// selection. The optional path prevents Advanced Custom channels from being
// selected for an endpoint they do not expose.
func GetChannelForRequest(group string, model string, retry int, requestPath string, filters ...func(*Channel) bool) (*Channel, error) {
	return GetChannelForRequestExcluding(group, model, retry, requestPath, nil, filters...)
}

// GetChannelForRequestExcluding is the database form of
// GetRandomSatisfiedChannelForRequestExcluding.
func GetChannelForRequestExcluding(group string, model string, retry int, requestPath string, exclude map[int]struct{}, filters ...func(*Channel) bool) (*Channel, error) {
	var abilities []Ability

	var err error
	if strings.TrimSpace(requestPath) == "" && len(filters) == 0 && len(exclude) == 0 {
		// Keep the existing query for the legacy path. Besides avoiding an
		// unnecessary full-model scan, this preserves the historical weighting
		// and retry behavior for every channel type.
		channelQuery, queryErr := getChannelQuery(group, model, retry)
		if queryErr != nil {
			return nil, queryErr
		}
		err = channelQuery.Order("weight DESC").Find(&abilities).Error
		if err != nil {
			return nil, err
		}
		return pickWeightedAbilityChannel(abilities)
	}

	// A path-aware lookup must filter before choosing the retry tier.
	// Looking up only the globally highest priority first would make an
	// incompatible Advanced Custom channel hide a compatible lower-priority
	// channel. Fetch all candidates, filter them, order native-first, then
	// apply the retry index to the remaining tiers.
	query := DB.Where(commonGroupCol+" = ? and model = ? and enabled = ?", group, model, true).
		Order("priority DESC").Order("weight DESC")
	if err = query.Find(&abilities).Error; err != nil {
		return nil, err
	}
	abilities = filterAbilitiesByRequestPath(abilities, requestPath, model, filters...)
	if len(abilities) == 0 {
		return nil, nil
	}
	channelIDs := lo.Uniq(lo.Map(abilities, func(ability Ability, _ int) int { return ability.ChannelId }))
	var channels []*Channel
	if err = DB.Where("id IN ?", channelIDs).Find(&channels).Error; err != nil {
		return nil, err
	}
	if len(channels) == 0 {
		// Stale ability rows: keep surfacing the database-consistency error.
		return pickWeightedAbilityChannel(abilities)
	}
	candidates := make([]supportedChannel, 0, len(channels))
	for _, channel := range channels {
		candidates = append(candidates, supportedChannel{channel: channel, support: orderingSupport(channel, requestPath, model)})
	}
	targetChannels, ok := selectRetryTier(orderChannelTiers(candidates), retry, exclude)
	if !ok {
		return nil, ErrChannelsExhausted
	}
	weightSum := 0
	for _, channel := range targetChannels {
		weightSum += channel.GetWeight() + 10
	}
	weight := common.GetRandomInt(weightSum)
	for _, channel := range targetChannels {
		weight -= channel.GetWeight() + 10
		if weight <= 0 {
			return channel, nil
		}
	}
	return targetChannels[len(targetChannels)-1], nil
}

func pickWeightedAbilityChannel(abilities []Ability) (*Channel, error) {
	if len(abilities) == 0 {
		return nil, nil
	}
	channel := Channel{}
	weightSum := uint(0)
	for _, ability_ := range abilities {
		weightSum += ability_.Weight + 10
	}
	// Randomly choose one
	weight := common.GetRandomInt(int(weightSum))
	for _, ability_ := range abilities {
		weight -= int(ability_.Weight) + 10
		if weight <= 0 {
			channel.Id = ability_.ChannelId
			break
		}
	}
	err := DB.First(&channel, "id = ?", channel.Id).Error
	return &channel, err
}

// selectAbilitiesAtRetryPriority keeps only candidates at the priority
// represented by retry. The input is expected to be ordered by priority
// descending, as returned by GetChannelForRequest's path-aware query.
func selectAbilitiesAtRetryPriority(abilities []Ability, retry int) []Ability {
	if len(abilities) == 0 {
		return abilities
	}
	if retry < 0 {
		retry = 0
	}

	priorities := make([]int64, 0, len(abilities))
	seen := make(map[int64]struct{}, len(abilities))
	for _, ability := range abilities {
		priority := int64(0)
		if ability.Priority != nil {
			priority = *ability.Priority
		}
		if _, ok := seen[priority]; ok {
			continue
		}
		seen[priority] = struct{}{}
		priorities = append(priorities, priority)
	}
	if len(priorities) == 0 {
		return nil
	}
	if retry >= len(priorities) {
		retry = len(priorities) - 1
	}
	target := priorities[retry]
	return lo.Filter(abilities, func(ability Ability, _ int) bool {
		priority := int64(0)
		if ability.Priority != nil {
			priority = *ability.Priority
		}
		return priority == target
	})
}

func filterAbilitiesByRequestPath(abilities []Ability, requestPath string, modelName string, filters ...func(*Channel) bool) []Ability {
	if (requestPath == "" && len(filters) == 0) || len(abilities) == 0 {
		return abilities
	}

	channelIDs := make([]int, 0, len(abilities))
	seen := make(map[int]struct{}, len(abilities))
	for _, ability := range abilities {
		if _, ok := seen[ability.ChannelId]; ok {
			continue
		}
		seen[ability.ChannelId] = struct{}{}
		channelIDs = append(channelIDs, ability.ChannelId)
	}

	var channels []*Channel
	if err := DB.Where("id IN ?", channelIDs).Find(&channels).Error; err != nil {
		if len(filters) > 0 {
			return nil
		}
		// Path filtering is an optional constraint. If the metadata lookup fails,
		// keep the historical candidate set and let the normal relay path report
		// any actual channel failure.
		return abilities
	}
	channelByID := make(map[int]*Channel, len(channels))
	for _, channel := range channels {
		channelByID[channel.Id] = channel
	}

	filtered := make([]Ability, 0, len(abilities))
	for _, ability := range abilities {
		channel, ok := channelByID[ability.ChannelId]
		if !ok {
			if len(filters) > 0 {
				continue
			}
			// Preserve stale ability rows so the subsequent channel lookup keeps
			// surfacing the existing database-consistency error.
			filtered = append(filtered, ability)
			continue
		}
		if ChannelSupportsRequestPath(channel, requestPath, modelName) && channelPassesFilters(channel, filters) {
			filtered = append(filtered, ability)
		}
	}
	return filtered
}

func (channel *Channel) AddAbilities(tx *gorm.DB) error {
	models_ := strings.Split(channel.Models, ",")
	groups_ := strings.Split(channel.Group, ",")
	abilitySet := make(map[string]struct{})
	abilities := make([]Ability, 0, len(models_))
	for _, model := range models_ {
		for _, group := range groups_ {
			key := group + "|" + model
			if _, exists := abilitySet[key]; exists {
				continue
			}
			abilitySet[key] = struct{}{}
			ability := Ability{
				Group:     group,
				Model:     model,
				ChannelId: channel.Id,
				Enabled:   channel.Status == common.ChannelStatusEnabled,
				Priority:  channel.Priority,
				Weight:    uint(channel.GetWeight()),
				Tag:       channel.Tag,
			}
			abilities = append(abilities, ability)
		}
	}
	if len(abilities) == 0 {
		return nil
	}
	// choose DB or provided tx
	useDB := DB
	if tx != nil {
		useDB = tx
	}
	for _, chunk := range lo.Chunk(abilities, 50) {
		err := useDB.Clauses(clause.OnConflict{DoNothing: true}).Create(&chunk).Error
		if err != nil {
			return err
		}
	}
	return nil
}

func (channel *Channel) DeleteAbilities() error {
	return DB.Where("channel_id = ?", channel.Id).Delete(&Ability{}).Error
}

// UpdateAbilities updates abilities of this channel.
// Make sure the channel is completed before calling this function.
func (channel *Channel) UpdateAbilities(tx *gorm.DB) error {
	isNewTx := false
	// 如果没有传入事务，创建新的事务
	if tx == nil {
		tx = DB.Begin()
		if tx.Error != nil {
			return tx.Error
		}
		isNewTx = true
		defer func() {
			if r := recover(); r != nil {
				tx.Rollback()
			}
		}()
	}

	// First delete all abilities of this channel
	err := tx.Where("channel_id = ?", channel.Id).Delete(&Ability{}).Error
	if err != nil {
		if isNewTx {
			tx.Rollback()
		}
		return err
	}

	// Then add new abilities
	models_ := strings.Split(channel.Models, ",")
	groups_ := strings.Split(channel.Group, ",")
	abilitySet := make(map[string]struct{})
	abilities := make([]Ability, 0, len(models_))
	for _, model := range models_ {
		for _, group := range groups_ {
			key := group + "|" + model
			if _, exists := abilitySet[key]; exists {
				continue
			}
			abilitySet[key] = struct{}{}
			ability := Ability{
				Group:     group,
				Model:     model,
				ChannelId: channel.Id,
				Enabled:   channel.Status == common.ChannelStatusEnabled,
				Priority:  channel.Priority,
				Weight:    uint(channel.GetWeight()),
				Tag:       channel.Tag,
			}
			abilities = append(abilities, ability)
		}
	}

	if len(abilities) > 0 {
		for _, chunk := range lo.Chunk(abilities, 50) {
			err = tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&chunk).Error
			if err != nil {
				if isNewTx {
					tx.Rollback()
				}
				return err
			}
		}
	}

	// 如果是新创建的事务，需要提交
	if isNewTx {
		return tx.Commit().Error
	}

	return nil
}

func UpdateAbilityStatus(channelId int, status bool) error {
	return DB.Model(&Ability{}).Where("channel_id = ?", channelId).Select("enabled").Update("enabled", status).Error
}

func UpdateAbilityStatusByTag(tag string, status bool) error {
	return DB.Model(&Ability{}).Where("tag = ?", tag).Select("enabled").Update("enabled", status).Error
}

func UpdateAbilityByTag(tag string, newTag *string, priority *int64, weight *uint) error {
	ability := Ability{}
	if newTag != nil {
		ability.Tag = newTag
	}
	if priority != nil {
		ability.Priority = priority
	}
	if weight != nil {
		ability.Weight = *weight
	}
	return DB.Model(&Ability{}).Where("tag = ?", tag).Updates(ability).Error
}

var fixLock = sync.Mutex{}

func FixAbility() (int, int, error) {
	lock := fixLock.TryLock()
	if !lock {
		return 0, 0, common.NewMessage("A repair task is already running. Please try again later")
	}
	defer fixLock.Unlock()

	err := DB.Exec("TRUNCATE TABLE abilities").Error
	if err != nil {
		common.SysLog(fmt.Sprintf("Truncate abilities failed: %s", err.Error()))
		return 0, 0, err
	}
	var channels []*Channel
	// Find all channels
	err = DB.Model(&Channel{}).Find(&channels).Error
	if err != nil {
		return 0, 0, err
	}
	if len(channels) == 0 {
		return 0, 0, nil
	}
	successCount := 0
	failCount := 0
	for _, chunk := range lo.Chunk(channels, 50) {
		ids := lo.Map(chunk, func(c *Channel, _ int) int { return c.Id })
		// Delete all abilities of this channel
		err = DB.Where("channel_id IN ?", ids).Delete(&Ability{}).Error
		if err != nil {
			common.SysLog(common.LogText("Delete abilities failed: %s", err.Error()))
			failCount += len(chunk)
			continue
		}
		// Then add new abilities
		for _, channel := range chunk {
			err = channel.AddAbilities(nil)
			if err != nil {
				common.SysLog(common.LogText("Add abilities for channel %d failed: %s", channel.Id, err.Error()))
				failCount++
			} else {
				successCount++
			}
		}
	}
	InitChannelCache()
	return successCount, failCount, nil
}

func channelPassesFilters(channel *Channel, filters []func(*Channel) bool) bool {
	for _, filter := range filters {
		if !filter(channel) {
			return false
		}
	}
	return true
}
