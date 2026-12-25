package model

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/service/openaicompat"
	"eflow.local/new-api/setting/model_setting"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Only the routing fragment changes. Never snapshot keys, request headers,
// proxy credentials, mutable usage counters or scheduler state.
type Sub2APIChange struct {
	ID         int
	ChannelID  int `gorm:"index"`
	Actor      int
	ChangedAt  int64
	FromType   int
	Before     string `gorm:"type:longtext"`
	After      string `gorm:"type:longtext"`
	Version    string
	RestoredAt int64
	RestoredBy int
}

func Sub2Version(ch Channel) string {
	ch.UsedQuota, ch.TestTime, ch.ResponseTime, ch.Balance, ch.BalanceUpdatedTime = 0, 0, 0, 0, 0
	ch.OtherInfo, ch.BalanceState = "", ""
	ch.ChannelInfo.MultiKeyPollingIndex = 0
	raw, _ := common.Marshal(ch)
	return common.GenerateHMAC("sub2-config:" + string(raw))
}

func Sub2AddressOK(ch *Channel) bool {
	if ch.BaseURL == nil {
		return false
	}
	u, err := url.Parse(*ch.BaseURL)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && !strings.HasSuffix(strings.TrimRight(u.Path, "/"), "/v1")
}

// Project only routes whose upstream semantics can be represented. An
// adaptor's implicit conversions become explicit entries for confirmation.
func Sub2MigrationRoutes(ch *Channel) (*dto.ChannelRouting, error) {
	if ch.Type != constant.ChannelTypeOpenAI && ch.Type != constant.ChannelTypeAnthropic && ch.Type != constant.ChannelTypeCustom {
		return nil, errors.New("type")
	}
	if !Sub2AddressOK(ch) {
		return nil, errors.New("base_url")
	}
	if ch.HeaderOverride != nil && strings.TrimSpace(*ch.HeaderOverride) != "" && strings.TrimSpace(*ch.HeaderOverride) != "{}" {
		return nil, errors.New("header_override")
	}
	if ch.OpenAIOrganization != nil && *ch.OpenAIOrganization != "" {
		return nil, errors.New("openai_organization")
	}
	if ch.ParamOverride != nil && strings.TrimSpace(*ch.ParamOverride) != "" && strings.TrimSpace(*ch.ParamOverride) != "{}" {
		return nil, errors.New("param_override")
	}
	if ch.ValidateSettings() != nil {
		return nil, errors.New("setting")
	}
	var settings dto.ChannelOtherSettings
	if ch.OtherSettings != "" && common.UnmarshalJsonStr(ch.OtherSettings, &settings) != nil {
		return nil, errors.New("settings")
	}
	if settings.ChannelRouting != nil && !settings.ChannelRouting.Usable() {
		return nil, errors.New("channel_routing")
	}
	old, stored := ch.GetChannelRouting()
	if stored && !routingGovernsChannel(ch) {
		return nil, errors.New("protocol_routing")
	}
	if ch.Type == constant.ChannelTypeCustom && (!stored || old.EffectiveDefault() != dto.ChannelRoutingDefaultReject) {
		return nil, errors.New("channel_routing.default")
	}
	if old.Validate(ch.Type) != nil {
		return nil, errors.New("channel_routing")
	}
	for _, name := range ch.GetModels() {
		if ch.Type != constant.ChannelTypeCustom && openaicompat.ShouldChatCompletionsUseResponsesGlobal(ch.Id, ch.Type, name) {
			return nil, errors.New("chat_to_responses")
		}
	}
	next := &dto.ChannelRouting{Default: dto.ChannelRoutingDefaultReject}
	covered := map[string]bool{}
	addAdapter := func(path string) error {
		route := dto.Sub2APIRoute(path)
		switch ch.Type {
		case constant.ChannelTypeOpenAI:
			if path == dto.SubMessages {
				route.AdvancedCustomRoute = dto.ProtocolChatFallbackRoute(path, constant.UpstreamProtocolMessages)
			}
		case constant.ChannelTypeAnthropic:
			if path == dto.SubChat {
				route.UpstreamPath = dto.SubMessages
				route.Converter = dto.AdvancedCustomConverterOpenAIChatCompletionsToAnthropicMessages
			} else if path != dto.SubMessages {
				return errors.New("adapter " + path)
			}
		default:
			return errors.New("adapter")
		}
		next.Routes = append(next.Routes, route)
		return nil
	}
	for _, route := range old.Routes {
		p := route.IncomingPath
		if len(route.Models) > 0 || route.FallbackToChat || covered[p] {
			return nil, errors.New("models / fallback_to_chat")
		}
		covered[p] = true
		switch route.EffectiveMode() {
		case dto.ChannelRouteModeReject:
			continue
		case dto.ChannelRouteModeProxy:
			next.Routes = append(next.Routes, route)
		case dto.ChannelRouteModeAdapter:
			if err := addAdapter(p); err != nil {
				return nil, err
			}
		default:
			return nil, errors.New("mode")
		}
	}
	if old.EffectiveDefault() == dto.ChannelRoutingDefaultAdapter {
		for _, p := range []string{dto.SubChat, dto.SubMessages, dto.SubResponses} {
			if !covered[p] && !(ch.Type == constant.ChannelTypeAnthropic && p == dto.SubResponses) {
				if err := addAdapter(p); err != nil {
					return nil, err
				}
			}
		}
	}
	if !covered[dto.AdvancedCustomModelListPath] {
		next.Routes = append(next.Routes, dto.Sub2APIRoute(dto.AdvancedCustomModelListPath))
	}
	if err := dto.ValidateSub2API(next); err != nil {
		return nil, err
	}
	for _, route := range next.Routes {
		if !route.SupportsPassThroughBody() && (ChannelPassThroughBody(ch) || model_setting.GetGlobalSettings().PassThroughRequestEnabled) {
			return nil, errors.New("pass_through_body_enabled")
		}
	}
	return next, nil
}

func LastSub2Change(id int) (Sub2APIChange, error) {
	var row Sub2APIChange
	err := DB.Where("channel_id = ? AND restored_at = 0", id).Order("id DESC").Limit(1).Find(&row).Error
	return row, err
}

var ErrSub2Conflict = errors.New("Sub2API configuration changed")

// Apply only a tested table, or pop the last snapshot. Database values outside
// the routing fragment remain live on both paths, including the original ID.
func ApplySub2Change(id, actor int, version string, next *dto.ChannelRouting, restore int) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		var ch Channel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&ch, id).Error; err != nil {
			return err
		}
		if Sub2Version(ch) != version {
			return ErrSub2Conflict
		}
		var fields map[string]json.RawMessage
		if ch.OtherSettings != "" {
			if err := common.UnmarshalJsonStr(ch.OtherSettings, &fields); err != nil {
				return err
			}
		}
		if fields == nil {
			fields = map[string]json.RawMessage{}
		}
		now := common.GetTimestamp()
		if restore != 0 {
			var row Sub2APIChange
			if err := tx.Where("channel_id = ? AND restored_at = 0", id).Order("id DESC").First(&row).Error; err != nil {
				return err
			}
			if row.ID != restore || row.Version != version || ch.Type != constant.ChannelTypeSub2API {
				return ErrSub2Conflict
			}
			ch.Type = row.FromType
			delete(fields, "channel_routing")
			if row.Before != "" {
				fields["channel_routing"] = json.RawMessage(row.Before)
			}
			raw, err := common.Marshal(fields)
			if err != nil {
				return err
			}
			ch.OtherSettings = string(raw)
			if err := tx.Model(&row).Updates(map[string]any{"restored_at": now, "restored_by": actor}).Error; err != nil {
				return err
			}
		} else {
			if err := dto.ValidateSub2API(next); err != nil {
				return err
			}
			if ch.Type != constant.ChannelTypeSub2API {
				expected, err := Sub2MigrationRoutes(&ch)
				if err != nil || !expected.SameRoutes(next) {
					return ErrSub2Conflict
				}
			}
			row := Sub2APIChange{Actor: actor, ChangedAt: now, FromType: ch.Type, ChannelID: id, Before: string(fields["channel_routing"])}
			next.ConfirmedAt = now
			next.ConfirmedBy = actor
			raw, err := common.Marshal(next)
			if err != nil {
				return err
			}
			row.After = string(raw)
			ch.Type = constant.ChannelTypeSub2API
			ch.OtherSettings, err = dto.SetChannelRoutingJSON(ch.OtherSettings, next)
			if err != nil {
				return err
			}
			row.Version = Sub2Version(ch)
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		return tx.Table("channels").Where("id = ?", id).Updates(map[string]any{"type": ch.Type, "settings": ch.OtherSettings, "balance_state": ""}).Error
	})
}
