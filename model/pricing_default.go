package model

import (
	"eflow.local/new-api/common"
	"eflow.local/new-api/internal/modelcatalog"
	"hash/crc32"
	"time"
)

// Virtual vendors are presentation-only. Reading a price list must not create
// database rows. Existing explicit vendor IDs retain their identity.
func resolvePricingCatalog(models []Model, vendors map[int]*Vendor, abilities []AbilityWithChannel) map[string]modelcatalog.Result {
	doc, err := GetModelCatalog()
	if err != nil {
		common.SysLog("invalid model catalog: " + err.Error())
		doc = modelcatalog.Empty()
	}
	resolver := modelcatalog.New(doc, CatalogRecords(models, vendors), GetModelContextWindows())
	results := map[string]modelcatalog.Result{}
	for _, ability := range abilities {
		if _, ok := results[ability.Model]; ok {
			continue
		}
		r := resolver.Resolve(ability.Model, time.Now())
		if r.VendorID == 0 && r.VendorName != "" {
			for id, v := range vendors {
				if v.Name == r.VendorName && (r.VendorID == 0 || id < r.VendorID) {
					r.VendorID = id
				}
			}
			if r.VendorID == 0 {
				id := -int(crc32.ChecksumIEEE([]byte(r.VendorName))&0x3fffffff) - 1
				for vendors[id] != nil && vendors[id].Name != r.VendorName {
					id--
				}
				r.VendorID = id
				vendors[id] = &Vendor{Id: id, Name: r.VendorName, Icon: r.Icon, Status: 1}
			}
		}
		results[ability.Model] = r
	}
	return results
}
