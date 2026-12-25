package operation_setting

import (
	"slices"
	"strings"

	"eflow.local/new-api/common"
	"eflow.local/new-api/setting/config"
)

// 模型广场「推荐」排序设置（按上游 c27abf362）。
const (
	ModelSquareSortManual = "manual"
	ModelSquareSortUsage  = "usage"
	ModelSquareSortMixed  = "mixed"

	ModelSquareMetricRequests = "requests"
	ModelSquareMetricTokens   = "tokens"
)

// ModelSquareSetting holds the Recommended order of the model square.
type ModelSquareSetting struct {
	SortMode   string   `json:"sort_mode"`   // manual, usage or mixed
	SortMetric string   `json:"sort_metric"` // usage metric: requests or tokens
	SortDays   int      `json:"sort_days"`   // usage period in days: 1, 7 or 30
	SortModels []string `json:"sort_models"` // manual order, or the pinned models in mixed mode
}

// 手动列表为空时，模型广场仍按名称排序，和接入前一致。
var modelSquareSetting = ModelSquareSetting{
	SortMode:   ModelSquareSortManual,
	SortMetric: ModelSquareMetricTokens,
	SortDays:   7,
	SortModels: []string{},
}

func init() {
	config.GlobalConfig.Register("model_square_setting", &modelSquareSetting)
}

// GetModelSquareSetting 返回配置管理器里当前生效设置的副本（eflow 的 Register 持有独立副本，
// 不能像上游那样直接返回包变量）。
func GetModelSquareSetting() ModelSquareSetting {
	return config.MustSnapshot[ModelSquareSetting]("model_square_setting")
}

var errInvalidModelSquareSetting = common.NewMessage("Invalid model square sort settings")

// ValidateModelSquareOption rejects model square order values the square cannot use.
// 不属于 model_square_setting 的键直接放行。
func ValidateModelSquareOption(key, value string) error {
	setting, ok := strings.CutPrefix(key, "model_square_setting.")
	if !ok {
		return nil
	}
	valid := false
	switch setting {
	case "sort_mode":
		valid = slices.Contains([]string{ModelSquareSortManual, ModelSquareSortUsage, ModelSquareSortMixed}, value)
	case "sort_metric":
		valid = value == ModelSquareMetricRequests || value == ModelSquareMetricTokens
	case "sort_days":
		valid = slices.Contains([]string{"1", "7", "30"}, value)
	case "sort_models":
		var names []string
		valid = common.UnmarshalJsonStr(value, &names) == nil
	}
	if !valid {
		return errInvalidModelSquareSetting
	}
	return nil
}
