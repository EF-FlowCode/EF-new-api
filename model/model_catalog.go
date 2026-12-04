package model

import (
	"crypto/sha256"
	"eflow.local/new-api/common"
	"eflow.local/new-api/internal/modelcatalog"
	"encoding/hex"
)

const ModelCatalogOption = "ModelCatalog"

func ModelCatalogRaw() string {
	common.OptionMapRWMutex.RLock()
	defer common.OptionMapRWMutex.RUnlock()
	return common.OptionMap[ModelCatalogOption]
}

func CatalogRevision(raw string) string {
	s := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(s[:])
}

func GetModelCatalog() (modelcatalog.Document, error) { return modelcatalog.Parse(ModelCatalogRaw()) }

func CatalogRecords(models []Model, vendors map[int]*Vendor) []modelcatalog.Record {
	records := make([]modelcatalog.Record, 0, len(models))
	for _, m := range models {
		r := modelcatalog.Record{ID: m.Id, Name: m.ModelName, Description: m.Description, Tags: m.Tags, Icon: m.Icon, Rule: m.NameRule, VendorID: m.VendorID}
		if v := vendors[m.VendorID]; v != nil {
			r.VendorName = v.Name
			r.VendorIcon = v.Icon
		}
		records = append(records, r)
	}
	return records
}

func LoadCatalogResolver() (*modelcatalog.Resolver, modelcatalog.Document, error) {
	d, err := GetModelCatalog()
	if err != nil {
		return nil, d, err
	}
	var models []Model
	var vendors []Vendor
	if err = DB.Find(&models).Error; err != nil {
		return nil, d, err
	}
	if err = DB.Find(&vendors).Error; err != nil {
		return nil, d, err
	}
	vm := map[int]*Vendor{}
	for i := range vendors {
		vm[vendors[i].Id] = &vendors[i]
	}
	return modelcatalog.New(d, CatalogRecords(models, vm), GetModelContextWindows()), d, nil
}

func ValidateModelCatalog(raw string) error { _, err := modelcatalog.Parse(raw); return err }
