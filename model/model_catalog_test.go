package model

import (
	"eflow.local/new-api/common"
	"reflect"
	"testing"
)

func TestCatalogDisplayPreservesMetadataAndUsesVirtualVendor(t *testing.T) {
	common.OptionMapRWMutex.Lock()
	old := common.OptionMap
	common.OptionMap = map[string]string{}
	common.OptionMapRWMutex.Unlock()
	defer func() { common.OptionMapRWMutex.Lock(); common.OptionMap = old; common.OptionMapRWMutex.Unlock() }()
	rows := []Model{{Id: 1, ModelName: "hy", NameRule: 1, Description: "series", Icon: "Hunyuan.Color", Status: 1}, {Id: 2, ModelName: "hy4", Description: "manual", Endpoints: `{"anthropic":"/v1/messages"}`, Status: 1}}
	original := append([]Model{}, rows...)
	vendors := map[int]*Vendor{}
	result := resolvePricingCatalog(rows, vendors, []AbilityWithChannel{{Ability: Ability{Model: "hy4"}}, {Ability: Ability{Model: "hy4flash"}}})
	if !reflect.DeepEqual(original, rows) {
		t.Fatal("display resolver mutated stored metadata")
	}
	if result["hy4"].Description != "manual" || result["hy4flash"].Icon != "Hunyuan.Color" {
		t.Fatal(result)
	}
	if result["hy4flash"].VendorID >= 0 || len(vendors) != 1 {
		t.Fatal("missing shared virtual vendor", vendors)
	}
	if err := validateOptionValues(map[string]string{ModelCatalogOption: `{"version":2}`}); err == nil {
		t.Fatal("invalid catalog passed option validation")
	}
}
