package controller

import (
	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/model"
	"errors"
)

func sub2Usage(body []byte) (*float64, error) {
	var usage struct {
		Balance      *float64 `json:"balance"`
		Remaining    *float64 `json:"remaining"`
		Valid        *bool    `json:"isValid"`
		Subscription *struct {
			Daily   *float64 `json:"daily_limit_usd"`
			Weekly  *float64 `json:"weekly_limit_usd"`
			Monthly *float64 `json:"monthly_limit_usd"`
		} `json:"subscription"`
	}
	if common.Unmarshal(body, &usage) != nil || usage.Valid != nil && !*usage.Valid {
		return nil, errors.New("invalid Sub2API usage")
	}
	value := usage.Remaining
	if value == nil {
		value = usage.Balance
	}
	if value == nil {
		return nil, errors.New("missing Sub2API balance")
	}
	if s := usage.Subscription; s != nil && s.Daily == nil && s.Weekly == nil && s.Monthly == nil {
		return nil, nil
	}
	return value, nil
}

func fetchSub2APIBalance(ch *model.Channel) (advancedCustomBalanceResult, error) {
	var result advancedCustomBalanceResult
	if ch.ChannelInfo.IsMultiKey {
		return result, common.NewMessage("Multi-key channels do not support balance queries")
	}
	body, err := fetchAdvancedCustomManagementBody(ch, dto.AdvancedCustomBalancePath)
	if err == nil {
		result.Balance, err = sub2Usage(body)
	}
	updates := map[string]any{"balance_state": "failed"}
	if err == nil {
		if result.Balance == nil {
			updates["balance_state"] = "unlimited"
		} else {
			updates["balance_state"] = "finite"
			updates["balance"] = *result.Balance
			updates["balance_updated_time"] = common.GetTimestamp()
		}
	}
	// Don't publish a result for credentials that changed during the request.
	db := model.DB.Table("channels").Where("id = ? AND type = ? AND `key` = ? AND base_url = ?", ch.Id, constant.ChannelTypeSub2API, ch.Key, ch.GetBaseURL())
	res := db.Updates(updates)
	if res.Error != nil {
		return advancedCustomBalanceResult{}, res.Error
	}
	if res.RowsAffected == 0 {
		var count int64
		if e := db.Count(&count).Error; e != nil || count != 1 {
			return advancedCustomBalanceResult{}, model.ErrSub2Conflict
		}
	}
	if err != nil {
		return result, common.NewMessage("Failed to update balance")
	}
	return result, nil
}
