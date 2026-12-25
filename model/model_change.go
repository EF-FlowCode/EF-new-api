package model

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"eflow.local/new-api/common"
	"gorm.io/gorm"
)

const (
	ChangePricing  = "pricing"
	ChangeMetadata = "metadata"
)

// Only model-specific values belong here. Never store the entire options map or a channel.
type ModelChange struct {
	ID        int64  `json:"id" gorm:"primaryKey;index:idx_change_kind,priority:2"`
	Kind      string `json:"kind" gorm:"size:16;index:idx_change_kind,priority:1;index:idx_change_subject,priority:1"`
	Name      string `json:"name" gorm:"size:255;index:idx_change_subject,priority:2"`
	ModelID   int    `json:"model_id" gorm:"index"`
	ActorID   int    `json:"actor_id"`
	ChangedAt int64  `json:"changed_at"`
	Previous  string `json:"previous" gorm:"type:mediumtext"`
	Next      string `json:"next" gorm:"type:mediumtext"`
	Restores  int64  `json:"restores,omitempty"`
}

func metadataValue(m *Model) (string, error) {
	if m == nil || m.DeletedAt.Valid {
		return "null", nil
	}
	// Explicitly omit derived associations, timestamps and channel identifiers.
	v := map[string]any{"model_name": m.ModelName, "description": m.Description, "icon": m.Icon,
		"tags": m.Tags, "endpoints": m.Endpoints, "vendor_id": m.VendorID, "status": m.Status,
		"sync_official": m.SyncOfficial, "name_rule": m.NameRule}
	raw, err := json.Marshal(v)
	return string(raw), err
}

func RecordMetadataChange(tx *gorm.DB, actorID int, before, after *Model) error {
	target := after
	if target == nil {
		target = before
	}
	if target == nil || target.Id <= 0 {
		return errors.New("invalid model history target")
	}
	previous, err := metadataValue(before)
	if err != nil {
		return err
	}
	next, err := metadataValue(after)
	if err != nil || previous == next {
		return err
	}
	return tx.Create(&ModelChange{Kind: ChangeMetadata, Name: target.ModelName, ModelID: target.Id, ActorID: actorID,
		ChangedAt: common.GetTimestamp(), Previous: previous, Next: next}).Error
}

func ListModelChanges(kind string, before int64, name string) ([]ModelChange, error) {
	var rows []ModelChange
	q := DB.Where("kind = ?", kind)
	if before > 0 {
		q = q.Where("id < ?", before)
	}
	if name != "" {
		q = q.Where("name = ?", name)
	}
	err := q.Order("id desc").Limit(50).Find(&rows).Error
	return rows, err
}

func pricingSnapshot(options map[string]string) (ModelPricingConfig, error) {
	raw, ok := options[ModelPricingOption]
	if !ok {
		var err error
		raw, err = packModelPricing(options)
		if err != nil {
			return ModelPricingConfig{}, err
		}
	}
	var doc ModelPricingConfig
	err := json.Unmarshal([]byte(raw), &doc)
	if err == nil && (doc.Version != 2 || doc.Models == nil) {
		err = errors.New("invalid pricing history source")
	}
	return doc, err
}

func samePricingJSON(a, b string) bool {
	if a == b {
		return true
	}
	decode := func(raw string) (any, error) {
		if strings.TrimSpace(raw) == "" {
			raw = "{}"
		}
		d := json.NewDecoder(strings.NewReader(raw))
		d.UseNumber()
		var value any
		if !json.Valid([]byte(raw)) {
			return nil, errors.New("invalid pricing snapshot")
		}
		err := d.Decode(&value)
		return value, err
	}
	x, err := decode(a)
	if err != nil {
		return false
	}
	y, err := decode(b)
	return err == nil && reflect.DeepEqual(x, y)
}

func checkPricingBase(current, updates, base map[string]string) error {
	if base == nil {
		return nil
	}
	expanded, err := expandModelPricing(current)
	if err != nil {
		return err
	}
	for key := range updates {
		if _, price := modelPricingFields[key]; !price && key != ModelPricingOption {
			continue
		}
		original, ok := base[key]
		if !ok || !samePricingJSON(original, expanded[key]) {
			return common.NewMessage("Prices changed. Reload before saving.")
		}
	}
	return nil
}

func recordPriceChanges(tx *gorm.DB, actor int, old ModelPricingConfig, raw string) error {
	var next ModelPricingConfig
	if err := json.Unmarshal([]byte(raw), &next); err != nil {
		return err
	}
	keys := map[string]struct{}{}
	for name := range old.Models {
		keys[name] = struct{}{}
	}
	for name := range next.Models {
		keys[name] = struct{}{}
	}
	names := make([]string, 0, len(keys))
	for name := range keys {
		names = append(names, name)
	}
	sort.Strings(names)
	rows := []ModelChange{}
	for _, name := range names {
		before, err := json.Marshal(old.Models[name])
		if err != nil {
			return err
		}
		after, err := json.Marshal(next.Models[name])
		if err != nil {
			return err
		}
		if bytes.Equal(before, after) {
			continue
		}
		rows = append(rows, ModelChange{Kind: ChangePricing, Name: name, ActorID: actor, ChangedAt: common.GetTimestamp(), Previous: string(before), Next: string(after)})
	}
	if len(rows) == 0 {
		return nil
	}
	return tx.CreateInBatches(&rows, 50).Error
}

type ModelRestorePlan struct {
	Ready   []int64 `json:"ready"`
	Skipped []int64 `json:"skipped"`
}

// The caller supplies history IDs, never editable snapshots. Recheck the latest
// revision as well as the actual value, including an intervening A -> B -> A.
func RestoreModelChanges(kind string, actor int, ids []int64, apply bool) (ModelRestorePlan, error) {
	plan := ModelRestorePlan{Ready: []int64{}, Skipped: []int64{}}
	if actor <= 0 || (kind != ChangePricing && kind != ChangeMetadata) || len(ids) == 0 || len(ids) > 50 {
		return plan, errors.New("invalid selection")
	}
	if kind == ChangePricing {
		optionMutationMutex.Lock()
		defer optionMutationMutex.Unlock()
	}
	var publish map[string]string
	err := DB.Transaction(func(tx *gorm.DB) error {
		var rows []ModelChange
		if err := tx.Where("kind = ? AND id IN ?", kind, ids).Order("id").Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) != len(ids) {
			return common.NewMessage("Invalid parameters")
		}
		var doc ModelPricingConfig
		if kind == ChangePricing {
			opts, err := optionValuesForUpdate(tx)
			if err != nil {
				return err
			}
			doc, err = pricingSnapshot(opts)
			if err != nil {
				return err
			}
		}
		for _, row := range rows {
			var current string
			var m Model
			newer := tx.Model(&ModelChange{}).Where("kind = ? AND id > ?", kind, row.ID)
			switch kind {
			case ChangePricing:
				b, err := json.Marshal(doc.Models[row.Name])
				if err != nil {
					return err
				}
				current = string(b)
				newer = newer.Where("name = ? AND BINARY name = ?", row.Name, row.Name)
			case ChangeMetadata:
				err := lockForUpdate(tx.Unscoped()).Where("id = ?", row.ModelID).Take(&m).Error
				if errors.Is(err, gorm.ErrRecordNotFound) {
					plan.Skipped = append(plan.Skipped, row.ID)
					continue
				}
				if err != nil {
					return err
				}
				current, err = metadataValue(&m)
				if err != nil {
					return err
				}
				newer = newer.Where("model_id = ?", row.ModelID)
			}
			var latest []ModelChange
			if err := lockForUpdate(newer).Select("id").Limit(1).Find(&latest).Error; err != nil {
				return err
			}
			if len(latest) != 0 || current != row.Next {
				plan.Skipped = append(plan.Skipped, row.ID)
				continue
			}
			if kind == ChangeMetadata {
				ok, err := restoreMetadata(tx, row, &m, apply)
				if err != nil {
					return err
				}
				if !ok {
					plan.Skipped = append(plan.Skipped, row.ID)
					continue
				}
			} else {
				var prior map[string]json.RawMessage
				if err := json.Unmarshal([]byte(row.Previous), &prior); err != nil {
					return err
				}
				if prior == nil {
					delete(doc.Models, row.Name)
				} else {
					doc.Models[row.Name] = prior
				}
			}
			plan.Ready = append(plan.Ready, row.ID)
			if apply {
				reversal := ModelChange{Kind: kind, ActorID: actor, ChangedAt: common.GetTimestamp(), Name: row.Name, ModelID: row.ModelID, Restores: row.ID, Previous: row.Next, Next: row.Previous}
				if err := tx.Create(&reversal).Error; err != nil {
					return err
				}
			}
		}
		if kind == ChangePricing && len(plan.Ready) > 0 {
			raw, err := json.Marshal(doc)
			if err != nil {
				return err
			}
			proposed := map[string]string{ModelPricingOption: string(raw)}
			if err = validateOptionValues(proposed); err != nil {
				return err
			}
			publish, err = consolidateModelPricingUpdate(tx, proposed)
			if err != nil {
				return err
			}
			if apply {
				return saveOptionValuesWithTx(tx, publish)
			}
		}
		return nil
	})
	if err != nil || !apply || len(plan.Ready) == 0 {
		return plan, err
	}
	if publish != nil {
		if err = publishOptionValues(publish); err != nil {
			if reloadErr := loadOptionsFromDatabaseLocked(); reloadErr != nil {
				err = errors.Join(err, reloadErr)
			}
			return plan, fmt.Errorf("%w: %w", ErrOptionSavedNotPublished, err)
		}
	}
	InvalidatePricingCache()
	return plan, nil
}

func restoreMetadata(tx *gorm.DB, row ModelChange, current *Model, apply bool) (bool, error) {
	if row.Previous == "null" {
		if !apply {
			return true, nil
		}
		return true, tx.Delete(current).Error
	}
	var prev Model
	if err := json.Unmarshal([]byte(row.Previous), &prev); err != nil {
		return false, err
	}
	if strings.TrimSpace(prev.ModelName) == "" {
		return false, nil
	}
	var duplicates []Model
	if err := lockForUpdate(tx).Where("model_name=? AND id<>?", prev.ModelName, current.Id).Limit(1).Find(&duplicates).Error; err != nil {
		return false, err
	}
	if len(duplicates) > 0 {
		return false, nil
	}
	if prev.VendorID > 0 && prev.VendorID != current.VendorID {
		var vendors []Vendor
		if err := tx.Where("id = ?", prev.VendorID).Find(&vendors).Error; err != nil {
			return false, err
		}
		if len(vendors) == 0 {
			return false, nil
		}
	}
	if !apply {
		return true, nil
	}
	prev.UpdatedTime = common.GetTimestamp()
	return true, tx.Unscoped().Model(current).Select("model_name", "description", "icon", "tags", "vendor_id", "endpoints", "status", "sync_official", "name_rule", "updated_time", "deleted_at").Updates(&prev).Error
}
