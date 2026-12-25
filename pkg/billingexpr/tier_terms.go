package billingexpr

import (
	"strings"

	"github.com/expr-lang/expr/ast"
	"github.com/expr-lang/expr/parser"
)

// TierTerms 是某个 tier(...) 档位的逐项系数，供结算写计费明细（billing_breakdown）。
type TierTerms struct {
	// Coefficients 按变量名给出档位里 `变量 * 系数` 的系数（表达式单位）。
	Coefficients map[string]float64
	// AmountScale 把表达式单位换算成金额（元）：v1 与 v2 的「/ 1000000」写法为 1e-6，
	// v2 直接写金额系数时为 1。
	AmountScale float64
}

// MatchedTierTerms 从表达式里找出名为 tier 的档位，要求档位金额是若干 `变量 * 数字`
// （或 `数字 * 变量`）之和；档位里有其它运算（param()、u()、max 等）时返回 ok=false，
// 调用方只记录档位合计。这里只读表达式结构，不重新计算扣费。
func MatchedTierTerms(exprStr, tier string) (TierTerms, bool) {
	version, body := ParseExprVersion(strings.TrimSpace(exprStr))
	tree, err := parser.Parse(strings.TrimSpace(body))
	if err != nil {
		return TierTerms{}, false
	}
	scale := 1e-6
	if version == 2 {
		scale = 1
		if divide, ok := tree.Node.(*ast.BinaryNode); ok && divide.Operator == "/" {
			if d, ok := nonNegativeNumericLiteral(divide.Right); ok && d == 1_000_000 {
				scale = 1e-6
			}
		}
	}
	var found ast.Node
	ast.Find(tree.Node, func(n ast.Node) bool {
		if found != nil {
			return false
		}
		call, ok := n.(*ast.CallNode)
		if !ok || len(call.Arguments) != 2 {
			return false
		}
		callee, ok := call.Callee.(*ast.IdentifierNode)
		if !ok || callee.Value != "tier" {
			return false
		}
		label, ok := call.Arguments[0].(*ast.StringNode)
		if !ok || label.Value != tier {
			return false
		}
		found = call.Arguments[1]
		return true
	})
	if found == nil {
		return TierTerms{}, false
	}
	coefficients := map[string]float64{}
	if !collectTierTerms(found, coefficients) {
		return TierTerms{}, false
	}
	return TierTerms{Coefficients: coefficients, AmountScale: scale}, true
}

func collectTierTerms(node ast.Node, out map[string]float64) bool {
	if binary, ok := node.(*ast.BinaryNode); ok && binary.Operator == "+" {
		return collectTierTerms(binary.Left, out) && collectTierTerms(binary.Right, out)
	}
	term, ok := node.(*ast.BinaryNode)
	if !ok || term.Operator != "*" {
		return false
	}
	variable, okVar := term.Left.(*ast.IdentifierNode)
	coefficient, okNum := nonNegativeNumericLiteral(term.Right)
	if !okVar || !okNum {
		variable, okVar = term.Right.(*ast.IdentifierNode)
		coefficient, okNum = nonNegativeNumericLiteral(term.Left)
	}
	if !okVar || !okNum {
		return false
	}
	switch variable.Value {
	case "p", "c", "cr", "cc", "cc1h", "cc12h", "img", "img_cr", "img_o", "ai", "ao":
	default:
		return false
	}
	out[variable.Value] += coefficient
	return true
}
