package controller

import (
	"strings"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/model"
)

// eflow: unified channel routing: the channel editor writes settings.channel_routing.

// applyChannelRoutingSave runs before a channel editor save stores settings
// carrying a usable channel_routing: a new or changed table is stamped with
// the operator and time (other keys are kept as sent). origin is the stored
// channel (nil when adding). vLLM / SGLang ignore stored tables, so their
// settings are left as sent.
func applyChannelRoutingSave(channel *model.Channel, origin *model.Channel, operator int) error {
	if channel == nil || strings.TrimSpace(channel.OtherSettings) == "" {
		return nil
	}
	channelType := channel.Type
	if channelType == 0 && origin != nil {
		channelType = origin.Type
	}
	if channelType == constant.ChannelTypeVLLM || channelType == constant.ChannelTypeSGLang {
		return nil
	}
	var sent struct {
		ChannelRouting *dto.ChannelRouting `json:"channel_routing"`
	}
	if err := common.UnmarshalJsonStr(channel.OtherSettings, &sent); err != nil || !sent.ChannelRouting.Usable() {
		return nil
	}
	routing := sent.ChannelRouting
	if origin != nil && origin.Type == channelType && strings.TrimSpace(origin.OtherSettings) != "" {
		var stored struct {
			ChannelRouting *dto.ChannelRouting `json:"channel_routing"`
		}
		if err := common.UnmarshalJsonStr(origin.OtherSettings, &stored); err == nil && stored.ChannelRouting.SameRoutes(routing) {
			return nil
		}
	}
	routing.ConfirmedAt = time.Now().Unix()
	routing.ConfirmedBy = operator
	next, err := dto.SetChannelRoutingJSON(channel.OtherSettings, routing)
	if err != nil {
		return err
	}
	channel.OtherSettings = next
	return nil
}
