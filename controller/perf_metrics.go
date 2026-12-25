package controller

import (
	"net/http"
	"strconv"
	"strings"

	"eflow.local/new-api/model"
	perfmetrics "eflow.local/new-api/pkg/perf_metrics"
	"eflow.local/new-api/service"
	"eflow.local/new-api/setting/operation_setting"
	"eflow.local/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
)

// GetPerfMetricsSummary 面向模型广场、排行榜、仪表盘（匿名访客与普通用户）：只汇总访问者可用的分组，
// 私有分组独有的模型名与性能不能经这里泄露。
func GetPerfMetricsSummary(c *gin.Context) {
	getPerfMetricsSummary(c, perfSummaryGroupsForUser(c))
}

// GetDashboardPerfMetricsSummary 管理员看全站性能（全部分组 + auto），路由上挂 AdminAuth。
func GetDashboardPerfMetricsSummary(c *gin.Context) {
	getPerfMetricsSummary(c, append(lo.Keys(ratio_setting.GetGroupRatioCopy()), "auto"))
}

func getPerfMetricsSummary(c *gin.Context, groups []string) {
	hours := 24
	if rawHours := c.Query("hours"); rawHours != "" {
		if parsed, err := strconv.Atoi(rawHours); err == nil {
			hours = parsed
		}
	}

	result, err := perfmetrics.QuerySummaryAll(hours, groups)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    result,
	})
}

func GetPerfMetrics(c *gin.Context) {
	modelName := c.Query("model")
	if modelName == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "model is required",
		})
		return
	}

	hours := 24
	if rawHours := c.Query("hours"); rawHours != "" {
		if parsed, err := strconv.Atoi(rawHours); err == nil {
			hours = parsed
		}
	}

	result, err := perfmetrics.Query(perfmetrics.QueryParams{
		Model: modelName,
		Group: c.Query("group"),
		Hours: hours,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	result.Groups = filterPerfGroupsForUser(c, result.Groups)

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    result,
	})
}

// perfUsableGroupsForUser returns the groups the requesting user can actually
// use (user group + additional customer tiers + region rule). Global ratio
// configuration alone is not an authorization check and would expose private
// groups such as work_china.
func perfUsableGroupsForUser(c *gin.Context) map[string]string {
	userGroup := ""
	var additionalTiers []string
	if rawID, ok := c.Get("id"); ok {
		if user, err := model.GetUserCache(rawID.(int)); err == nil {
			userGroup = user.Group
			additionalTiers = user.AdditionalCustomerTiers.Values()
		}
	}
	usable := service.GetUserEffectiveGroups(userGroup, additionalTiers)
	region := strings.ToUpper(strings.TrimSpace(c.GetHeader("CF-IPCountry")))
	if _, matched := operation_setting.GetWebGroupSetting().GetRegionRule(region); matched {
		for group := range usable {
			if !operation_setting.GetWebGroupSetting().IsGroupAvailable(region, group) {
				delete(usable, group)
			}
		}
	}
	return usable
}

// filterPerfGroupsForUser keeps performance data aligned with the groups the
// requesting user can actually use.
func filterPerfGroupsForUser(c *gin.Context, groups []perfmetrics.GroupResult) []perfmetrics.GroupResult {
	usable := perfUsableGroupsForUser(c)
	return lo.Filter(groups, func(g perfmetrics.GroupResult, _ int) bool {
		if g.Group == "auto" {
			return true
		}
		_, ok := usable[g.Group]
		return ok
	})
}

// perfSummaryGroupsForUser 是汇总查询的分组白名单：与性能明细同一套可见规则（用户分组 + 附加等级 + 地区规则），
// 再与 GroupRatio 取交集（与原来全站汇总的口径一致，已删除的分组不计）；auto 仅在访问者可用时计入
// （auto 下失败的请求可能记成 auto 组，带出任意模型名）。
// 返回非 nil 切片：QuerySummaryAll 把空切片当作“0 个分组”，不会退化成全站。
func perfSummaryGroupsForUser(c *gin.Context) []string {
	usable := perfUsableGroupsForUser(c)
	groups := make([]string, 0, len(usable))
	if _, ok := usable["auto"]; ok {
		groups = append(groups, "auto")
	}
	for group := range ratio_setting.GetGroupRatioCopy() {
		if group == "auto" {
			continue
		}
		if _, ok := usable[group]; ok {
			groups = append(groups, group)
		}
	}
	return groups
}
