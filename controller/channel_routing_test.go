package controller

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/internal/testconfig"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupChannelRoutingTest(t *testing.T) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)
	testconfig.Set(t, "global", map[string]string{})
	db := testdb.OpenMySQL8(t, &model.Channel{}, &model.Ability{})
	oldDB, oldLogDB := model.DB, model.LOG_DB
	oldRedis, oldCache := common.RedisEnabled, common.MemoryCacheEnabled
	model.DB, model.LOG_DB = db, db
	common.RedisEnabled, common.MemoryCacheEnabled = false, false
	t.Cleanup(func() {
		model.DB, model.LOG_DB = oldDB, oldLogDB
		common.RedisEnabled, common.MemoryCacheEnabled = oldRedis, oldCache
	})
	return db
}

func createRoutingChannel(t *testing.T, db *gorm.DB, name string, channelType int, settings string) *model.Channel {
	t.Helper()
	baseURL := "https://upstream.example"
	channel := &model.Channel{Name: name, Type: channelType, Key: "sk-" + name, BaseURL: &baseURL, Group: "default",
		Models: "m,claude-x", Status: 1, OtherSettings: settings}
	require.NoError(t, db.Create(channel).Error)
	return channel
}

func storedSettings(t *testing.T, db *gorm.DB, id int) string {
	t.Helper()
	var channel model.Channel
	require.NoError(t, db.Select("settings").First(&channel, id).Error)
	return channel.OtherSettings
}

// The editor saves the routing table as sent and stamps a new or changed
// table; the retired routing keys are neither read nor rewritten (phase 8).
func TestUpdateChannelStoresRoutingTableMySQL(t *testing.T) {
	db := setupChannelRoutingTest(t)
	retired := `"upstream_protocols":["chat","responses"],"rejected_protocols":["messages"],"upstream_protocols_confirmed_at":1700000000,"upstream_protocols_confirmed_by":3`
	channel := createRoutingChannel(t, db, "editor", constant.ChannelTypeOpenAI, `{`+retired+`}`)

	update := func(settings string) *httptest.ResponseRecorder {
		t.Helper()
		body, err := common.Marshal(map[string]any{"id": channel.Id, "type": constant.ChannelTypeOpenAI, "settings": settings})
		require.NoError(t, err)
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPut, "/api/channel/", bytes.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("id", 9)
		UpdateChannel(c)
		return recorder
	}

	// Without a table nothing is added and the retired keys are only kept.
	require.Contains(t, update(`{`+retired+`,"claude_beta_query":false}`).Body.String(), `"success":true`)
	require.NotContains(t, storedSettings(t, db, channel.Id), "channel_routing")
	require.Contains(t, storedSettings(t, db, channel.Id), retired)
	// ... and they no longer route: the type defaults serve every entry the
	// OpenAI adaptor can, Messages included although it is "rejected".
	undeclared := &model.Channel{Id: channel.Id, Type: constant.ChannelTypeOpenAI, OtherSettings: storedSettings(t, db, channel.Id)}
	require.Equal(t, model.RequestPathNative, model.ChannelRequestPathSupport(undeclared, "/v1/chat/completions", "m"))
	require.Equal(t, model.RequestPathNative, model.ChannelRequestPathSupport(undeclared, "/v1/responses", "m"))
	require.NotEqual(t, model.RequestPathUnsupported, model.ChannelRequestPathSupport(undeclared, "/v1/messages", "m"), "rejected_protocols is ignored")

	// An invalid table is refused.
	invalid := update(`{"channel_routing":{"routes":[{"incoming_path":"/v1/chat/completions","mode":"sideways"}]}}`)
	require.Contains(t, invalid.Body.String(), `"success":false`)
	require.NotContains(t, storedSettings(t, db, channel.Id), "channel_routing")

	// "Only Chat native, others to Chat" with Chat fallback off.
	table := `{"default":"adapter","routes":[` +
		`{"incoming_path":"/v1/messages","upstream_path":"/v1/chat/completions","converter":"anthropic_messages_to_openai_chat_completions","auth":{"type":"header","name":"Authorization","value":"Bearer {api_key}"},"mode":"proxy"},` +
		`{"incoming_path":"/v1/chat/completions","mode":"adapter"},` +
		`{"incoming_path":"/v1/responses","upstream_path":"/v1/chat/completions","converter":"openai_responses_to_openai_chat_completions","auth":{"type":"header","name":"Authorization","value":"Bearer {api_key}"},"mode":"proxy"}]}`
	require.Contains(t, update(`{`+retired+`,"channel_routing":`+table+`}`).Body.String(), `"success":true`)
	raw := storedSettings(t, db, channel.Id)
	for _, fragment := range []string{`"upstream_protocols":["chat","responses"]`, `"rejected_protocols":["messages"]`, `"upstream_protocols_confirmed_at":1700000000`, `"upstream_protocols_confirmed_by":3`} {
		require.Contains(t, raw, fragment, "no dual write: the retired keys stay as they were")
	}
	saved := dto.ChannelOtherSettings{}
	require.NoError(t, common.UnmarshalJsonStr(raw, &saved))
	require.Equal(t, 9, saved.ChannelRouting.ConfirmedBy)
	stamp := saved.ChannelRouting.ConfirmedAt
	require.NotZero(t, stamp)

	// Resaving the stored table (as the editor sends it back) keeps the stamp.
	resent := dto.ChannelOtherSettings{}
	require.NoError(t, common.UnmarshalJsonStr(storedSettings(t, db, channel.Id), &resent))
	resent.ChannelRouting.ConfirmedBy = 0
	encoded, err := common.Marshal(resent)
	require.NoError(t, err)
	require.Contains(t, update(string(encoded)).Body.String(), `"success":true`)
	again := dto.ChannelOtherSettings{}
	require.NoError(t, common.UnmarshalJsonStr(storedSettings(t, db, channel.Id), &again))
	require.Equal(t, stamp, again.ChannelRouting.ConfirmedAt)

	// The routing now follows the stored table.
	stored := &model.Channel{Id: channel.Id, Type: constant.ChannelTypeOpenAI, OtherSettings: storedSettings(t, db, channel.Id)}
	require.Equal(t, model.RequestPathFallback, model.ChannelRequestPathSupport(stored, "/v1/responses", "m"))
}

func TestValidateChannelRoutingPerType(t *testing.T) {
	cases := []struct {
		name        string
		channelType int
		settings    string
		wantErr     string
	}{
		{"fallback on Advanced Custom", constant.ChannelTypeCustom, `{"channel_routing":{"routes":[{"incoming_path":"/v1/chat/completions","upstream_path":"/c","mode":"proxy","fallback_to_chat":true}]}}`, "fallback_to_chat"},
		{"adapter route with converter", constant.ChannelTypeOpenAI, `{"channel_routing":{"routes":[{"incoming_path":"/v1/messages","mode":"adapter","converter":"none"}]}}`, "must not set"},
		{"unknown default", constant.ChannelTypeAnthropic, `{"channel_routing":{"default":"maybe"}}`, "default"},
		{"management route not proxy", constant.ChannelTypeCustom, `{"channel_routing":{"routes":[{"incoming_path":"/v1/models","mode":"reject"}]}}`, "proxy"},
		{"preset table", constant.ChannelTypeAnthropic, `{"channel_routing":{"default":"adapter","routes":[{"incoming_path":"/v1/messages","mode":"adapter","fallback_to_chat":false},{"incoming_path":"/v1/chat/completions","mode":"reject"},{"incoming_path":"/v1/responses","mode":"reject"}]}}`, ""},
		{"gemini reject route", constant.ChannelTypeGemini, `{"channel_routing":{"routes":[{"incoming_path":"/v1/embeddings","mode":"reject"}]}}`, ""},
		// Model sync on a Custom channel needs the table's /v1/models route;
		// a retired advanced_custom does not count.
		{"sync without model route", constant.ChannelTypeCustom, `{"upstream_model_update_check_enabled":true,"advanced_custom":{"advanced_routes":[{"incoming_path":"/v1/models","upstream_path":"/v1/models","converter":"none"}]},"channel_routing":{"default":"reject","routes":[{"incoming_path":"/v1/chat/completions","upstream_path":"/v1/chat/completions","converter":"none","mode":"proxy"}]}}`, "/v1/models"},
		{"sync with model route", constant.ChannelTypeCustom, `{"upstream_model_update_check_enabled":true,"channel_routing":{"default":"reject","routes":[{"incoming_path":"/v1/chat/completions","upstream_path":"/v1/chat/completions","converter":"none","mode":"proxy"},{"incoming_path":"/v1/models","upstream_path":"/v1/models","converter":"none","mode":"proxy"}]}}`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateChannel(&model.Channel{Type: tc.channelType, OtherSettings: tc.settings}, false)
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}
