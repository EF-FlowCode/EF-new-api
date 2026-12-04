package controller

import (
	"strings"

	"eflow.local/new-api/setting/system_setting"
)

// paymentReturnLanding 是支付网关把浏览器送回站内时的落点：充值账单页。
// 与前端 /console/log、/console/topup 两个兼容路由的去向一致。
const paymentReturnLanding = "/topup-history"

// paymentReturnURL 返回支付完成、取消或失败后默认的回跳地址。
func paymentReturnURL() string {
	base := strings.TrimRight(system_setting.GetServerAddress(), "/")
	return base + paymentReturnLanding
}
