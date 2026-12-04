package controller

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type channelPriorityResponse struct {
	Success bool                       `json:"success"`
	Message string                     `json:"message"`
	Data    model.ChannelPriorityOrder `json:"data"`
}

func callChannelPriority(t *testing.T, handler gin.HandlerFunc, method string, body string) channelPriorityResponse {
	t.Helper()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(method, "/api/channel/priority", strings.NewReader(body))
	handler(c)
	require.Equal(t, http.StatusOK, recorder.Code)
	var response channelPriorityResponse
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	return response
}

func TestChannelPriorityHandlers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testdb.OpenMySQL8(t, &model.Channel{}, &model.Ability{})
	previousDB, previousMemoryCache := model.DB, common.MemoryCacheEnabled
	// Keep the shared channel cache untouched; the reorder still refreshes pricing hints.
	model.DB, common.MemoryCacheEnabled = db, false
	t.Cleanup(func() { model.DB, common.MemoryCacheEnabled = previousDB, previousMemoryCache })

	high, low := int64(10), int64(0)
	channels := []model.Channel{
		{Name: "high", Priority: &high, Status: common.ChannelStatusEnabled},
		{Name: "low", Priority: &low, Status: common.ChannelStatusEnabled},
	}
	require.NoError(t, db.Create(&channels).Error)
	require.NoError(t, db.Create(&model.Ability{Group: "default", Model: "m", ChannelId: channels[1].Id, Priority: &low, Enabled: true}).Error)

	order := callChannelPriority(t, GetChannelPriorityOrder, http.MethodGet, "")
	require.True(t, order.Success)
	require.Len(t, order.Data.Items, 2)
	require.NotEmpty(t, order.Data.Revision)

	invalid := callChannelPriority(t, ReorderChannelPriority, http.MethodPost, "{")
	assert.False(t, invalid.Success)
	assert.Equal(t, model.ErrChannelPriorityInvalid.Error(), invalid.Message)

	stale := callChannelPriority(t, ReorderChannelPriority, http.MethodPost,
		`{"revision":"stale","id":`+strconv.Itoa(channels[1].Id)+`,"target_id":`+strconv.Itoa(channels[0].Id)+`,"position":"before"}`)
	assert.False(t, stale.Success)
	assert.Equal(t, model.ErrChannelPriorityConflict.Error(), stale.Message)

	moved := callChannelPriority(t, ReorderChannelPriority, http.MethodPost,
		`{"revision":"`+order.Data.Revision+`","id":`+strconv.Itoa(channels[1].Id)+`,"target_id":`+strconv.Itoa(channels[0].Id)+`,"position":"before"}`)
	require.True(t, moved.Success, moved.Message)
	require.Len(t, moved.Data.Changes, 1)
	require.NotNil(t, moved.Data.Changes[0].Priority)
	assert.Equal(t, int64(20), *moved.Data.Changes[0].Priority)

	var ability model.Ability
	require.NoError(t, db.Where("channel_id = ?", channels[1].Id).First(&ability).Error)
	require.NotNil(t, ability.Priority)
	assert.Equal(t, int64(20), *ability.Priority)
}
