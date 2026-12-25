package billingbreakdown

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	_ "time/tzdata" // 测试镜像不一定带时区库，分时倍率样本需要 Asia/Shanghai

	"github.com/stretchr/testify/require"
)

// 前后端共用的旧日志计费过程夹具，前端测试见 format-billing-fixture.test.ts。
const sharedFixturePath = "../../web/src/features/usage-logs/lib/billing-formula-cases.json"

type fixtureCase struct {
	Name string `json:"name"`
	Log  struct {
		ModelName        string `json:"model_name"`
		PromptTokens     int    `json:"prompt_tokens"`
		CompletionTokens int    `json:"completion_tokens"`
		CreatedAt        int64  `json:"created_at"`
	} `json:"log"`
	Expr     string          `json:"expr"`
	Other    map[string]any  `json:"other"`
	Expected json.RawMessage `json:"expected"`
}

func loadFixture(t *testing.T) []fixtureCase {
	t.Helper()
	data, err := os.ReadFile(sharedFixturePath)
	require.NoError(t, err)
	var file struct {
		Cases []fixtureCase `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(data, &file))
	require.NotEmpty(t, file.Cases)
	return file.Cases
}

// partialEqual 只比较 expected 里出现的字段；数组长度必须相同；数字容差 1e-9。
func partialEqual(path string, expected, actual any) error {
	switch e := expected.(type) {
	case map[string]any:
		a, ok := actual.(map[string]any)
		if !ok {
			return fmt.Errorf("%s: want object, got %v", path, actual)
		}
		for k, ev := range e {
			if err := partialEqual(path+"."+k, ev, a[k]); err != nil {
				return err
			}
		}
	case []any:
		a, ok := actual.([]any)
		if !ok || len(a) != len(e) {
			return fmt.Errorf("%s: want %d items, got %v", path, len(e), actual)
		}
		for i := range e {
			if err := partialEqual(fmt.Sprintf("%s[%d]", path, i), e[i], a[i]); err != nil {
				return err
			}
		}
	case float64:
		a, ok := actual.(float64)
		if !ok || math.Abs(a-e) > 1e-9 {
			return fmt.Errorf("%s: want %v, got %v", path, e, actual)
		}
	default:
		if fmt.Sprint(expected) != fmt.Sprint(actual) {
			return fmt.Errorf("%s: want %v, got %v", path, expected, actual)
		}
	}
	return nil
}

func TestLegacyFormulaMatchesSharedFixture(t *testing.T) {
	for _, tc := range loadFixture(t) {
		t.Run(tc.Name, func(t *testing.T) {
			other := Other(tc.Other)
			if tc.Expr != "" {
				other["expr_b64"] = base64.StdEncoding.EncodeToString([]byte(tc.Expr))
			}
			f := BuildLegacyFormula(LegacyLog{
				ModelName:        tc.Log.ModelName,
				PromptTokens:     tc.Log.PromptTokens,
				CompletionTokens: tc.Log.CompletionTokens,
				CreatedAt:        tc.Log.CreatedAt,
			}, other)
			if string(tc.Expected) == "null" {
				require.Nil(t, f)
				return
			}
			require.NotNil(t, f)
			var expected, actual any
			require.NoError(t, json.Unmarshal(tc.Expected, &expected))
			raw, err := json.Marshal(f)
			require.NoError(t, err)
			require.NoError(t, json.Unmarshal(raw, &actual))
			require.NoError(t, partialEqual("formula", expected, actual))
		})
	}
}

func TestLegacyBreakdownTextAndRecompute(t *testing.T) {
	other := Other{"model_ratio": 3.25, "completion_ratio": 4.153846153846154, "cache_tokens": 1024.0, "cache_ratio": 0.2, "group_ratio": 0.2, "user_group_ratio": -1.0}
	log := LegacyLog{ModelName: "kimi-k2.6", PromptTokens: 3754, CompletionTokens: 1970}
	b := FromLegacy(BuildLegacyFormula(log, other), other, 7227, 500000)
	require.NotNil(t, b)
	require.Equal(t, SourceReconstructed, b.Source)
	require.True(t, b.Consistent(7227))
	require.False(t, b.Consistent(7300))
	require.Equal(t,
		"输入Tokens 3,754 - 缓存读取 1,024 = 2,730 tokens；输入 2,730 tokens × 6.5元/百万tokens = 0.017745元；"+
			"输出 1,970 tokens × 27元/百万tokens = 0.05319元；缓存读取 1,024 tokens × 1.3元/百万tokens = 0.0013312元；"+
			"0.0722662元 × 分组倍率 0.2 = 0.01445324元",
		b.TextZh())
}

func TestBreakdownComputeOrderAndJSON(t *testing.T) {
	b := &Breakdown{
		Mode:        ModeTieredExpr,
		Items:       []Item{TokenItem("p", "Input", 1000, 2), TokenItem("c", "Output", 500, 8)},
		Multipliers: []Factor{{Key: "time", Label: "Time-based pricing", Value: 2}},
		Extras:      []Item{CountItem("web_search", "Web Search", UnitCalls, 2, 10, 1000)},
		GroupRatio:  0.5,
		Post:        []Factor{{Key: "n", Label: "Price parameter: n", Value: 3}},
	}
	b.Finish(0, 500000)
	// ((0.002 + 0.004) × 2 + 0.02) × 0.5 × 3
	require.InDelta(t, 0.006, b.Subtotal, 1e-12)
	require.InDelta(t, 0.048, b.Total, 1e-12)
	require.Equal(t, 24000, b.RecomputedQuota())
	text := b.TextZh()
	require.True(t, strings.HasSuffix(text, "((0.006元 × 分时倍率 2) + 0.02元) × 分组倍率 0.5 × 价格参数 n 3 = 0.048元"), text)

	other := map[string]any{}
	Attach(other, b)
	raw, err := json.Marshal(other)
	require.NoError(t, err)
	var decoded Other
	require.NoError(t, json.Unmarshal(raw, &decoded))
	back := FromOther(decoded)
	require.NotNil(t, back)
	require.Equal(t, SourceRecorded, back.Source)
	require.InDelta(t, b.Total, back.Total, 1e-12)
	require.Len(t, back.Extras, 1)
}

func TestBreakdownConsistencyAdjustments(t *testing.T) {
	b := (&Breakdown{Items: []Item{TokenItem("p", "Input", 1, 0.01)}, GroupRatio: 1, Adjust: AdjustMinOne}).Finish(1, 500000)
	require.True(t, b.Consistent(1))
	b = (&Breakdown{Items: []Item{TokenItem("p", "Input", 100, 2)}, GroupRatio: 1, Adjust: AdjustNoUsage}).Finish(0, 500000)
	require.True(t, b.Consistent(0))
	require.False(t, b.Consistent(100))
}

func TestFormatHelpers(t *testing.T) {
	require.Equal(t, "1,234,567", FormatTokens(1234567))
	require.Equal(t, "999", FormatTokens(999))
	require.Equal(t, "0.1", FormatNumber(0.1+0.2-0.2))
	require.Equal(t, "27", FormatNumber(6.5*4.153846153846154))
}
