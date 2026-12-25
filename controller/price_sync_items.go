package controller

import (
	"encoding/json"
	"fmt"

	"eflow.local/new-api/common"
	"eflow.local/new-api/setting/billing_setting"
)

// Decode pricing entries separately. Missing and malformed values must not
// become zero prices or prevent unrelated models from being reviewed.
func decodeSyncPricingItems(raw json.RawMessage) (map[string]any, []string, error) {
	var items []json.RawMessage
	if err := common.Unmarshal(raw, &items); err != nil {
		return nil, nil, err
	}
	converted := make(map[string]any)
	var skipped []string
	for i, item := range items {
		var row map[string]any
		if err := common.Unmarshal(item, &row); err != nil {
			skipped = append(skipped, fmt.Sprintf("#%d", i+1))
			continue
		}
		name, _ := row["model_name"].(string)
		if name == "" {
			skipped = append(skipped, fmt.Sprintf("#%d", i+1))
			continue
		}
		fields := syncPricingRow(row)
		if fields == nil {
			skipped = append(skipped, name)
			continue
		}
		for field, v := range fields {
			if converted[field] == nil {
				converted[field] = map[string]any{}
			}
			converted[field].(map[string]any)[name] = v
		}
	}
	return converted, skipped, nil
}

func syncPricingRow(row map[string]any) map[string]any {
	mode, okMode := row["billing_mode"].(string)
	expr, okExpr := row["billing_expr"].(string)
	if (row["billing_mode"] != nil && !okMode) || (row["billing_expr"] != nil && !okExpr) {
		return nil
	}
	fields := make(map[string]any)
	if billing_setting.IsExpressionBillingMode(mode) {
		if expr == "" {
			return nil
		}
		fields["billing_mode"] = billing_setting.NormalizeExpressionBillingMode(mode, expr)
		fields["billing_expr"] = expr
		return fields
	}
	if (mode != "" && mode != "ratio") || expr != "" {
		return nil
	}
	kind, ok := asFloat64(row["quota_type"])
	if !ok || (kind != 0 && kind != 1) {
		return nil
	}
	for field := range numericPricingSyncFields {
		if (field == "model_price") != (kind == 1) {
			continue
		}
		if row[field] == nil {
			if field == "model_price" || field == "model_ratio" || field == "completion_ratio" {
				return nil
			}
			continue
		}
		value, ok := asFloat64(row[field])
		if !ok || !isValidNonNegativeCost(value) {
			return nil
		}
		fields[field] = value
	}
	return fields
}
