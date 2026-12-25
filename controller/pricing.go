package controller

import (
	"maps"
	"net/http"
	"strconv"
	"strings"

	"eflow.local/new-api/common"
	"eflow.local/new-api/model"
	"eflow.local/new-api/service"
	"eflow.local/new-api/setting/operation_setting"
	"eflow.local/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
)

func filterPricingByUsableGroups(pricing []model.Pricing, usableGroup map[string]string) []model.Pricing {
	if len(pricing) == 0 {
		return pricing
	}
	if len(usableGroup) == 0 {
		return []model.Pricing{}
	}

	filtered := make([]model.Pricing, 0, len(pricing))
	for _, item := range pricing {
		// eflow: 不仅决定模型是否展示，还要把 EnableGroup 裁剪成用户实际可用
		// 分组的交集，避免隐藏/无权限分组名经由 enable_groups 泄露到模型广场
		// 卡片（前端 model-card 直接读该字段；分组下拉/详情用 usable_group 取
		// 交集本身安全，此处对齐三者）。含 all 的模型保留 all 本身，其余分组同样
		// 只留可用的（上游 8542c9d64）。item 是 range 拷贝，重新赋值 slice 头不
		// 会污染 GetPricing 的共享缓存。
		visibleGroups := make([]string, 0, len(item.EnableGroup))
		for _, group := range item.EnableGroup {
			if _, ok := usableGroup[group]; ok || group == "all" {
				visibleGroups = append(visibleGroups, group)
			}
		}
		if len(visibleGroups) == 0 {
			continue
		}
		item.EnableGroup = visibleGroups
		if item.Knowledge != nil {
			knowledge := *item.Knowledge
			knowledge.BatchGroups = nil
			for _, group := range item.Knowledge.BatchGroups {
				if _, ok := usableGroup[group]; ok {
					knowledge.BatchGroups = append(knowledge.BatchGroups, group)
				}
			}
			item.Knowledge = &knowledge
		}
		filtered = append(filtered, item)
	}
	return filtered
}

func filterPricingGroupEndpointOverrides(overrides map[string]model.PricingGroupEndpointOverride, usableGroup map[string]string) map[string]model.PricingGroupEndpointOverride {
	filtered := make(map[string]model.PricingGroupEndpointOverride)
	for group, override := range overrides {
		if group == "default" {
			filtered[group] = override
		} else if _, ok := usableGroup[group]; ok {
			filtered[group] = override
		}
	}
	return filtered
}

func GetPricing(c *gin.Context) {
	pricing := model.GetPricing()
	userId, exists := c.Get("id")
	usableGroup := map[string]string{}
	groupRatio := map[string]float64{}
	maps.Copy(groupRatio, ratio_setting.GetGroupRatioCopy())
	var group string
	var additionalTiers []string
	isRoot := false
	if exists {
		user, err := model.GetUserCache(userId.(int))
		if err == nil {
			group = user.Group
			additionalTiers = user.AdditionalCustomerTiers.Values()
			isRoot = user.Role >= common.RoleRootUser
			for g := range groupRatio {
				groupRatio[g], _ = service.GetUserGroupRatio(group, additionalTiers, g)
			}
		}
	}

	usableGroup = service.GetUserEffectiveGroups(group, additionalTiers)
	region := strings.ToUpper(strings.TrimSpace(c.GetHeader("CF-IPCountry")))
	if _, matched := operation_setting.GetWebGroupSetting().GetRegionRule(region); matched {
		for groupName := range usableGroup {
			if !operation_setting.GetWebGroupSetting().IsGroupAvailable(region, groupName) {
				delete(usableGroup, groupName)
			}
		}
	}
	pricing = filterPricingByUsableGroups(pricing, usableGroup)
	// Plugin source identity and task rules are Root editor data; the shared
	// cache holds the full view, so strip per request for everyone else.
	if !isRoot {
		for i := range pricing {
			pricing[i] = model.PublicPricing(pricing[i])
		}
	}
	configuredEndpointOverrides := model.GetPricingGroupEndpointOverrides()
	groupEndpointOverrides := filterPricingGroupEndpointOverrides(
		configuredEndpointOverrides,
		usableGroup,
	)
	// check groupRatio contains usableGroup
	for group := range ratio_setting.GetGroupRatioCopy() {
		if _, ok := usableGroup[group]; !ok {
			delete(groupRatio, group)
		}
	}

	autoGroups := make([]string, 0)
	for _, name := range service.GetUserAutoGroup(group, additionalTiers) {
		if _, ok := usableGroup[name]; ok {
			autoGroups = append(autoGroups, name)
		}
	}
	c.JSON(200, gin.H{
		"success":                  true,
		"data":                     pricing,
		"vendors":                  model.GetVendors(),
		"group_ratio":              groupRatio,
		"usable_group":             usableGroup,
		"supported_endpoint":       model.GetSupportedEndpointMap(),
		"group_endpoint_overrides": groupEndpointOverrides,
		"auto_groups":              autoGroups,
		// eflow: 只有模型名的先后顺序、没有用量数值；pricing 已按访问者可见分组过滤，
		// 私有分组的模型不会出现在顺序里（按上游 c27abf362）。
		"model_order":     service.BuildModelSquareOrder(pricing),
		"pricing_version": "a42d372ccf0b5dd13ecf71203521f9d2",
	})
}

type modelSquareUsage struct {
	ModelName  string `json:"model_name"`
	Icon       string `json:"icon,omitempty"`
	VendorName string `json:"vendor_name,omitempty"`
	VendorIcon string `json:"vendor_icon,omitempty"`
	Requests   int64  `json:"requests"`
	Tokens     int64  `json:"tokens"`
}

// GetModelSquareUsage lists every model of the model square, whichever group
// can see it, with its usage for the order preview（按上游 c27abf362）。
// eflow: 返回全站绝对请求数与 token，路由只给 Root（router 里挂 RootAuth）。
func GetModelSquareUsage(c *gin.Context) {
	days := c.DefaultQuery("days", "7")
	if err := operation_setting.ValidateModelSquareOption("model_square_setting.sort_days", days); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, err)
		return
	}
	dayCount, _ := strconv.Atoi(days)
	totals, err := service.GetModelUsageTotals(dayCount)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	usage := make(map[string]model.ModelUsageTotal, len(totals))
	for _, total := range totals {
		usage[total.ModelName] = total
	}
	pricing := model.GetPricing()
	vendors := make(map[int]model.PricingVendor)
	for _, vendor := range model.GetVendors() {
		vendors[vendor.ID] = vendor
	}
	rows := make([]modelSquareUsage, 0, len(pricing))
	for _, item := range pricing {
		vendor := vendors[item.VendorID]
		total := usage[item.ModelName]
		rows = append(rows, modelSquareUsage{
			ModelName:  item.ModelName,
			Icon:       item.Icon,
			VendorName: vendor.Name,
			VendorIcon: vendor.Icon,
			Requests:   total.Requests,
			Tokens:     total.Tokens,
		})
	}
	common.ApiSuccess(c, rows)
}

func ResetModelRatio(c *gin.Context) {
	defaultStr := ratio_setting.DefaultModelRatio2JSONString()
	err := model.UpdateOptionsByActor(c.GetInt("id"), map[string]string{"ModelRatio": defaultStr}, nil, nil)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	err = ratio_setting.UpdateModelRatioByJSONString(defaultStr)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccessT(c, "Model ratios reset", nil)
}
