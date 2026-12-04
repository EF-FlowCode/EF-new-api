package controller

import (
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/model"
	"github.com/stretchr/testify/assert"
)

func newRestoreTestChannel(status int, reason string, statusList map[int]int) *model.Channel {
	channel := &model.Channel{
		Status:      status,
		ChannelInfo: model.ChannelInfo{IsMultiKey: true, MultiKeySize: 2, MultiKeyStatusList: statusList},
	}
	channel.SetOtherInfo(map[string]any{"status_reason": reason, "status_time": int64(1234)})
	return channel
}

func TestRestoreMultiKeyChannelIfAvailable(t *testing.T) {
	const allKeys = "All keys are disabled"
	oneEnabled := func() map[int]int { return map[int]int{1: common.ChannelStatusAutoDisabled} }

	t.Run("all keys failed then one enabled restores the channel", func(t *testing.T) {
		channel := newRestoreTestChannel(common.ChannelStatusAutoDisabled, allKeys, oneEnabled())
		restoreMultiKeyChannelIfAvailable(channel)
		assert.Equal(t, common.ChannelStatusEnabled, channel.Status)
		assert.Equal(t, "", channel.GetOtherInfo()["status_reason"])
	})

	t.Run("manual channel disable is kept", func(t *testing.T) {
		channel := newRestoreTestChannel(common.ChannelStatusManuallyDisabled, allKeys, oneEnabled())
		restoreMultiKeyChannelIfAvailable(channel)
		assert.Equal(t, common.ChannelStatusManuallyDisabled, channel.Status)
	})

	t.Run("auto disable for another reason is kept", func(t *testing.T) {
		channel := newRestoreTestChannel(common.ChannelStatusAutoDisabled, "upstream 401", oneEnabled())
		restoreMultiKeyChannelIfAvailable(channel)
		assert.Equal(t, common.ChannelStatusAutoDisabled, channel.Status)
		assert.Equal(t, "upstream 401", channel.GetOtherInfo()["status_reason"])
	})

	t.Run("still no enabled key keeps the channel disabled", func(t *testing.T) {
		channel := newRestoreTestChannel(common.ChannelStatusAutoDisabled, allKeys,
			map[int]int{0: common.ChannelStatusAutoDisabled, 1: common.ChannelStatusManuallyDisabled})
		restoreMultiKeyChannelIfAvailable(channel)
		assert.Equal(t, common.ChannelStatusAutoDisabled, channel.Status)
	})
}
