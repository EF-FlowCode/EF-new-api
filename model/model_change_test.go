package model

import (
	"eflow.local/new-api/common"
	"eflow.local/new-api/internal/testdb"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestModelChangePricingRestore(t *testing.T) {
	oldDB, oldOpts := DB, common.OptionMap
	t.Cleanup(func() { DB = oldDB; common.OptionMap = oldOpts })
	DB = testdb.OpenMySQL8(t, &Option{}, &ModelChange{})
	common.OptionMap = map[string]string{}
	key := "ModelRatio"
	original := `{"m":1,"n":3,"x":4}`
	next := `{"m":2,"n":5,"x":4}`
	raw, err := packModelPricing(map[string]string{key: original})
	require.NoError(t, err)
	require.NoError(t, saveOptionValuesWithTx(DB, map[string]string{ModelPricingOption: raw}))
	save := func(base, after string) error {
		return UpdateOptionsByActor(42, map[string]string{key: after}, map[string]string{key: base}, nil)
	}
	require.NoError(t, save(original, next))
	require.Error(t, save(original, `{}`))
	rows, err := ListModelChanges(ChangePricing, 0, "")
	require.NoError(t, err)
	require.Len(t, rows, 2)
	require.Equal(t, 42, rows[0].ActorID)
	ids := []int64{rows[0].ID, rows[1].ID}
	preview, err := RestoreModelChanges(ChangePricing, 42, ids, false)
	require.NoError(t, err)
	require.Len(t, preview.Ready, 2)
	// Concurrent write with an ABA change. Final price alone cannot detect this.
	tmp := `{"m":6,"n":5,"x":9}`
	require.NoError(t, save(next, tmp))
	require.NoError(t, save(tmp, `{"m":2,"n":5,"x":9}`))
	done, err := RestoreModelChanges(ChangePricing, 43, ids, true)
	require.NoError(t, err)
	require.Equal(t, []int64{rows[1].ID}, done.Skipped)
	require.Equal(t, []int64{rows[0].ID}, done.Ready)
	var stored Option
	require.NoError(t, DB.Where("options.key = ?", ModelPricingOption).First(&stored).Error)
	values, err := unpackModelPricing(stored.Value)
	require.NoError(t, err)
	require.JSONEq(t, `{"m":2,"n":3,"x":9}`, values[key])
	again, err := RestoreModelChanges(ChangePricing, 43, ids, true)
	require.NoError(t, err)
	require.Empty(t, again.Ready)
	require.Len(t, again.Skipped, 2)
	_, err = RestoreModelChanges(ChangeMetadata, 43, ids, true)
	require.Error(t, err)
}

func TestModelChangeMetadataRestore(t *testing.T) {
	db := useModelIntegrationTestDB(t, &Model{}, &ModelChange{})
	old := Model{ModelName: "a", Description: "old", Status: 1, SyncOfficial: 1}
	require.NoError(t, db.Create(&old).Error)
	newer := old
	newer.Description = "new"
	newer.Status = 0
	require.NoError(t, db.Save(&newer).Error)
	require.NoError(t, RecordMetadataChange(db, 42, &old, &newer))
	rows, err := ListModelChanges(ChangeMetadata, 0, "a")
	require.NoError(t, err)
	require.Len(t, rows, 1)
	ids := []int64{rows[0].ID}
	preview, err := RestoreModelChanges(ChangeMetadata, 42, ids, false)
	require.NoError(t, err)
	require.Equal(t, ids, preview.Ready)
	require.NoError(t, db.Model(&Model{}).Where("id=?", old.Id).Update("description", "changed").Error)
	result, err := RestoreModelChanges(ChangeMetadata, 43, ids, true)
	require.NoError(t, err)
	require.Equal(t, ids, result.Skipped)
	require.NoError(t, db.Save(&newer).Error)
	result, err = RestoreModelChanges(ChangeMetadata, 43, ids, true)
	require.NoError(t, err)
	require.Equal(t, ids, result.Ready)
	var saved Model
	require.NoError(t, db.First(&saved, old.Id).Error)
	require.Equal(t, old.Description, saved.Description)
	require.Equal(t, 1, saved.Status)
	require.NoError(t, db.Delete(&saved).Error)
	require.NoError(t, RecordMetadataChange(db, 42, &old, nil))
	rows, err = ListModelChanges(ChangeMetadata, 0, "a")
	require.NoError(t, err)
	require.Equal(t, "null", rows[0].Next)
	result, err = RestoreModelChanges(ChangeMetadata, 42, []int64{rows[0].ID}, true)
	require.NoError(t, err)
	require.Len(t, result.Ready, 1)
	require.NoError(t, db.First(&Model{}, old.Id).Error)
}
