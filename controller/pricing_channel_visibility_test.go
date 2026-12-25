package controller

import (
	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/model"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestPricingChannelRecovery(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	defer model.InvalidatePricingCache()
	require.NoError(t, db.Create(&model.Channel{Id: 11, Name: "square", Status: common.ChannelStatusEnabled, Type: constant.ChannelTypeOpenAI}).Error)
	require.NoError(t, db.Create(&[]model.Ability{{Model: "demo", ChannelId: 11, Group: "public", Enabled: true}, {Model: "missing", ChannelId: 999, Group: "public", Enabled: true}}).Error)
	for _, status := range []int{common.ChannelStatusEnabled, common.ChannelStatusManuallyDisabled, common.ChannelStatusAutoDisabled, common.ChannelStatusEnabled} {
		require.NoError(t, db.Model(&model.Channel{}).Where("id = ?", 11).Update("status", status).Error)
		model.InvalidatePricingCache()
		prices := pricingByModelName(model.GetPricing())
		require.NotContains(t, prices, "missing")
		_, ok := prices["demo"]
		require.Equal(t, status == common.ChannelStatusEnabled, ok)
	}
}
