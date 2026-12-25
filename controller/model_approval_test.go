package controller

import (
	"eflow.local/new-api/common"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"testing"
)

func TestModelMetadataEndpointApproval(t *testing.T) {
	up := upstreamModel{Endpoints: []byte(`{"openai":"/v1/chat/completions"}`)}
	fields := metadataChanges(model.Model{}, "", up)
	require.Len(t, fields, 1)
	require.True(t, fields[0].Fill)
	require.False(t, metadataChanges(model.Model{Endpoints: "manual"}, "", up)[0].Fill)
	require.Empty(t, metadataChanges(model.Model{Endpoints: syncEndpoints(up.Endpoints)}, "", up))
	require.Empty(t, syncEndpoints([]byte(`{"openai":"https://example.org"}`)))
}

func TestModelMetadataApproval(t *testing.T) {
	db := openTokenControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Model{}, &model.Vendor{}, &model.ModelChange{}, &model.Ability{}))
	existing := model.Model{ModelName: "local", Icon: "keep", SyncOfficial: 1, Status: 1, Endpoints: "manual"}
	require.NoError(t, saveModelMeta(77, &existing, "create"))
	disabled := model.Model{ModelName: "excluded", SyncOfficial: 0, Status: 1}
	require.NoError(t, disabled.Insert())
	require.NoError(t, db.Create(&model.Ability{Group: "default", ChannelId: 1, Model: "new", Enabled: true}).Error)
	upstream := map[string]upstreamModel{
		"local":    {ModelName: "local", Description: "fill", Icon: "replace", VendorName: "unselected"},
		"new":      {ModelName: "new", Description: "new description"},
		"excluded": {ModelName: "excluded", Description: "blocked"},
	}
	run := func(req syncRequest, apply bool) (result gin.H, err error) {
		err = db.Transaction(func(tx *gorm.DB) error {
			result, err = syncModelMetadataTx(tx, 77, req, apply, []string{"excluded", "local", "new"}, upstream, nil)
			return err
		})
		return
	}
	preview, err := run(syncRequest{}, false)
	require.NoError(t, err)
	require.Equal(t, []string{"new"}, preview["missing"])
	diff := preview["conflicts"].([]metadataConflict)
	require.Len(t, diff, 1)
	require.True(t, diff[0].Fields[0].Fill)
	require.False(t, diff[0].Fields[1].Fill)
	req := syncRequest{Confirmed: true, PreviewHash: preview["preview_hash"].(string), Overwrite: []overwriteField{{"local", []string{"description"}}}}
	upstream["local"] = upstreamModel{ModelName: "local", Description: "modified"}
	_, err = run(req, true)
	require.ErrorIs(t, err, errStaleMetadata)
	upstream["local"] = upstreamModel{ModelName: "local", Description: "fill", Icon: "replace", VendorName: "unselected"}
	result, err := run(req, true)
	require.NoError(t, err)
	require.Equal(t, 1, result["created_models"])
	require.Equal(t, 0, result["created_vendors"])
	var after model.Model
	require.NoError(t, db.First(&after, existing.Id).Error)
	require.Equal(t, "fill", after.Description)
	require.Equal(t, "keep", after.Icon)
	require.Equal(t, "manual", after.Endpoints)
	after.Status = 0
	require.NoError(t, saveModelMeta(77, &after, "status"))
	require.NoError(t, saveModelMeta(77, &after, "delete"))
	var changes []model.ModelChange
	require.NoError(t, db.Order("id").Find(&changes).Error)
	require.Len(t, changes, 5)
	require.Equal(t, "null", changes[4].Next)
	require.Contains(t, changes[3].Previous, `"status":1`)
	require.Contains(t, changes[3].Next, `"status":0`)
}

func TestChannelApprovalIsolation(t *testing.T) {
	db := openTokenControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.Ability{}))
	for id := 1; id <= 2; id++ {
		channel := model.Channel{Id: id, Name: "approval", Key: "test", Group: "default", Models: "old", Status: common.ChannelStatusEnabled, Type: 1}
		channel.SetOtherSettings(dto.ChannelOtherSettings{UpstreamModelUpdateAutoSyncEnabled: true, UpstreamModelUpdateCheckEnabled: true})
		require.NoError(t, db.Create(&channel).Error)
		require.NoError(t, channel.UpdateAbilities(nil))
		settings := channel.GetOtherSettings()
		settings.UpstreamModelUpdateLastRemovedModels = []string{"old"}
		settings.UpstreamModelUpdateLastDetectedModels = []string{"r2-unpriced-model"}
		require.NoError(t, persistDetection(&channel, settings))
		require.False(t, channel.GetOtherSettings().UpstreamModelUpdateAutoSyncEnabled)
	}
	var channel model.Channel
	require.NoError(t, db.First(&channel, 1).Error)
	require.Equal(t, "old", channel.Models)
	_, _, _, _, _, err := applyChannelUpstreamModelUpdates(&channel, []string{"r2-unpriced-model"}, nil, nil)
	require.Error(t, err)
	require.NoError(t, db.First(&channel, 1).Error)
	_, _, pending, _, changed, err := applyChannelUpstreamModelUpdates(&channel, nil, nil, []string{"old"})
	require.NoError(t, err)
	require.True(t, changed)
	require.Equal(t, []string{"r2-unpriced-model"}, pending)
	var abilities []model.Ability
	require.NoError(t, db.Find(&abilities).Error)
	require.Len(t, abilities, 1)
	require.Equal(t, 2, abilities[0].ChannelId)
}
