package controller

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/internal/testconfig"
	"eflow.local/new-api/internal/testdb"
	"eflow.local/new-api/model"
	"eflow.local/new-api/setting"
	"eflow.local/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type tokenAPIResponse struct {
	Success bool            `json:"success"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

type tokenPageResponse struct {
	Items []tokenResponseItem `json:"items"`
}

type tokenResponseItem struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Key    string `json:"key"`
	Status int    `json:"status"`
}

type tokenKeyResponse struct {
	Key string `json:"key"`
}

type legacyToken struct {
	Id                 int    `gorm:"primaryKey"`
	UserId             int    `gorm:"index"`
	Key                string `gorm:"column:key;type:char(48);uniqueIndex"`
	Status             int    `gorm:"default:1"`
	Name               string `gorm:"index"`
	CreatedTime        int64  `gorm:"bigint"`
	AccessedTime       int64  `gorm:"bigint"`
	ExpiredTime        int64  `gorm:"bigint;default:-1"`
	RemainQuota        int    `gorm:"default:0"`
	UnlimitedQuota     bool
	ModelLimitsEnabled bool
	ModelLimits        string  `gorm:"type:text"`
	AllowIps           *string `gorm:"default:''"`
	UsedQuota          int     `gorm:"default:0"`
	Group              string  `gorm:"column:group;default:''"`
	CrossGroupRetry    bool
	DeletedAt          gorm.DeletedAt `gorm:"index"`
}

func (legacyToken) TableName() string {
	return "tokens"
}

func openTokenControllerTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	gin.SetMode(gin.TestMode)
	db := testdb.OpenMySQL8(t)
	oldDB, oldLogDB := model.DB, model.LOG_DB
	oldRedisEnabled := common.RedisEnabled
	model.DB, model.LOG_DB = db, db
	common.RedisEnabled = false

	t.Cleanup(func() {
		model.DB, model.LOG_DB = oldDB, oldLogDB
		common.RedisEnabled = oldRedisEnabled
	})

	return db
}

func migrateTokenControllerTestDB(t *testing.T, db *gorm.DB) {
	t.Helper()

	if err := db.AutoMigrate(&model.Token{}); err != nil {
		t.Fatalf("failed to migrate token table: %v", err)
	}
}

func setupTokenControllerTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	db := openTokenControllerTestDB(t)
	migrateTokenControllerTestDB(t, db)
	return db
}

func seedToken(t *testing.T, db *gorm.DB, userID int, name string, rawKey string) *model.Token {
	t.Helper()

	token := &model.Token{
		UserId:         userID,
		Name:           name,
		Key:            rawKey,
		Status:         common.TokenStatusEnabled,
		CreatedTime:    1,
		AccessedTime:   1,
		ExpiredTime:    -1,
		RemainQuota:    100,
		UnlimitedQuota: true,
		Group:          "default",
	}
	if err := db.Create(token).Error; err != nil {
		t.Fatalf("failed to create token: %v", err)
	}
	return token
}

func seedTokenUser(t *testing.T, db *gorm.DB, userID int, group string, additionalTiers []string) {
	t.Helper()
	if err := db.AutoMigrate(&model.User{}); err != nil {
		t.Fatalf("failed to migrate user table: %v", err)
	}
	user := model.User{
		Id:                      userID,
		Username:                fmt.Sprintf("token-user-%d", userID),
		Password:                "test-password",
		DisplayName:             fmt.Sprintf("Token User %d", userID),
		Group:                   group,
		AdditionalCustomerTiers: model.NewGroupList(additionalTiers),
	}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("failed to create token user: %v", err)
	}
}

func newAuthenticatedContext(t *testing.T, method string, target string, body any, userID int) (*gin.Context, *httptest.ResponseRecorder) {
	t.Helper()

	var requestBody *bytes.Reader
	if body != nil {
		payload, err := common.Marshal(body)
		if err != nil {
			t.Fatalf("failed to marshal request body: %v", err)
		}
		requestBody = bytes.NewReader(payload)
	} else {
		requestBody = bytes.NewReader(nil)
	}

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(method, target, requestBody)
	if body != nil {
		ctx.Request.Header.Set("Content-Type", "application/json")
	}
	ctx.Set("id", userID)
	return ctx, recorder
}

func decodeAPIResponse(t *testing.T, recorder *httptest.ResponseRecorder) tokenAPIResponse {
	t.Helper()

	var response tokenAPIResponse
	if err := common.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("failed to decode api response: %v", err)
	}
	return response
}

func getTokenKeyColumnType(t *testing.T, db *gorm.DB) string {
	t.Helper()

	var columnType string
	if err := db.Raw(`SELECT COLUMN_TYPE FROM information_schema.columns
		WHERE table_schema = DATABASE() AND table_name = ? AND column_name = ?`,
		"tokens", "key").Scan(&columnType).Error; err != nil {
		t.Fatalf("failed to inspect token key column: %v", err)
	}
	return strings.ToLower(columnType)
}

func runTokenMigrationCompatibilityTest(t *testing.T, db *gorm.DB) {
	t.Helper()

	legacyKey := strings.Repeat("a", 48)
	longKey := strings.Repeat("b", 64)

	if err := db.AutoMigrate(&legacyToken{}); err != nil {
		t.Fatalf("failed to create legacy token schema: %v", err)
	}
	if err := db.Create(&legacyToken{
		UserId:             7,
		Key:                legacyKey,
		Status:             common.TokenStatusEnabled,
		Name:               "legacy-token",
		CreatedTime:        1,
		AccessedTime:       1,
		ExpiredTime:        -1,
		RemainQuota:        100,
		UnlimitedQuota:     true,
		ModelLimitsEnabled: false,
		ModelLimits:        "",
		AllowIps:           common.GetPointer(""),
		UsedQuota:          0,
		Group:              "default",
		CrossGroupRetry:    false,
	}).Error; err != nil {
		t.Fatalf("failed to seed legacy token row: %v", err)
	}

	if got := getTokenKeyColumnType(t, db); got != "char(48)" {
		t.Fatalf("expected legacy key column type char(48), got %q", got)
	}

	migrateTokenControllerTestDB(t, db)

	if got := getTokenKeyColumnType(t, db); got != "varchar(128)" {
		t.Fatalf("expected migrated key column type varchar(128), got %q", got)
	}

	var migratedToken model.Token
	if err := db.First(&migratedToken, "name = ?", "legacy-token").Error; err != nil {
		t.Fatalf("failed to load migrated token row: %v", err)
	}
	if migratedToken.Key != legacyKey {
		t.Fatalf("expected migrated token key %q, got %q", legacyKey, migratedToken.Key)
	}
	if migratedToken.Name != "legacy-token" {
		t.Fatalf("expected migrated token name to be preserved, got %q", migratedToken.Name)
	}

	inserted := model.Token{
		UserId:             8,
		Name:               "long-token",
		Key:                longKey,
		Status:             common.TokenStatusEnabled,
		CreatedTime:        1,
		AccessedTime:       1,
		ExpiredTime:        -1,
		RemainQuota:        200,
		UnlimitedQuota:     true,
		ModelLimitsEnabled: false,
		ModelLimits:        "",
		AllowIps:           common.GetPointer(""),
		UsedQuota:          0,
		Group:              "default",
		CrossGroupRetry:    false,
	}
	if err := db.Create(&inserted).Error; err != nil {
		t.Fatalf("failed to insert long token after migration: %v", err)
	}

	var fetched model.Token
	if err := db.First(&fetched, "id = ?", inserted.Id).Error; err != nil {
		t.Fatalf("failed to fetch long token after migration: %v", err)
	}
	if fetched.Key != longKey {
		t.Fatalf("expected long token key %q, got %q", longKey, fetched.Key)
	}
}

func TestTokenAutoMigrateUsesVarchar128KeyColumn(t *testing.T) {
	db := setupTokenControllerTestDB(t)

	if got := getTokenKeyColumnType(t, db); got != "varchar(128)" {
		t.Fatalf("expected key column type varchar(128), got %q", got)
	}
}

func TestTokenMigrationFromChar48ToVarchar128(t *testing.T) {
	db := openTokenControllerTestDB(t)
	runTokenMigrationCompatibilityTest(t, db)
}

func TestGetAllTokensMasksKeyInResponse(t *testing.T) {
	db := setupTokenControllerTestDB(t)
	token := seedToken(t, db, 1, "list-token", "abcd1234efgh5678")
	seedToken(t, db, 2, "other-user-token", "zzzz1234yyyy5678")

	ctx, recorder := newAuthenticatedContext(t, http.MethodGet, "/api/token/?p=1&size=10", nil, 1)
	GetAllTokens(ctx)

	response := decodeAPIResponse(t, recorder)
	if !response.Success {
		t.Fatalf("expected success response, got message: %s", response.Message)
	}

	var page tokenPageResponse
	if err := common.Unmarshal(response.Data, &page); err != nil {
		t.Fatalf("failed to decode token page response: %v", err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("expected exactly one token, got %d", len(page.Items))
	}
	if page.Items[0].Key != token.GetMaskedKey() {
		t.Fatalf("expected masked key %q, got %q", token.GetMaskedKey(), page.Items[0].Key)
	}
	if strings.Contains(recorder.Body.String(), token.Key) {
		t.Fatalf("list response leaked raw token key: %s", recorder.Body.String())
	}
}

func TestSearchTokensMasksKeyInResponse(t *testing.T) {
	db := setupTokenControllerTestDB(t)
	token := seedToken(t, db, 1, "searchable-token", "ijkl1234mnop5678")

	ctx, recorder := newAuthenticatedContext(t, http.MethodGet, "/api/token/search?keyword=searchable-token&p=1&size=10", nil, 1)
	SearchTokens(ctx)

	response := decodeAPIResponse(t, recorder)
	if !response.Success {
		t.Fatalf("expected success response, got message: %s", response.Message)
	}

	var page tokenPageResponse
	if err := common.Unmarshal(response.Data, &page); err != nil {
		t.Fatalf("failed to decode search response: %v", err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("expected exactly one search result, got %d", len(page.Items))
	}
	if page.Items[0].Key != token.GetMaskedKey() {
		t.Fatalf("expected masked search key %q, got %q", token.GetMaskedKey(), page.Items[0].Key)
	}
	if strings.Contains(recorder.Body.String(), token.Key) {
		t.Fatalf("search response leaked raw token key: %s", recorder.Body.String())
	}
}

// 状态筛选按实际状态：库里仍是「启用」的过期 / 耗尽令牌要归到对应状态，
// 分页总数与筛选一致，两个列表接口口径相同。
func TestTokenListStatusFilterMySQL(t *testing.T) {
	db := setupTokenControllerTestDB(t)
	now := common.GetTimestamp()
	past, future := now-3600, now+3600

	seed := func(userID int, name string, status int, expiredAt int64, remain int, unlimited bool) {
		t.Helper()
		token := &model.Token{
			UserId: userID, Name: name, Key: fmt.Sprintf("status-%d-%s", userID, name),
			Status: status, ExpiredTime: expiredAt, RemainQuota: remain, UnlimitedQuota: unlimited,
		}
		if err := db.Create(token).Error; err != nil {
			t.Fatalf("failed to create token %s: %v", name, err)
		}
	}
	seed(1, "on-unlimited", common.TokenStatusEnabled, -1, 0, true)
	seed(1, "on-limited", common.TokenStatusEnabled, future, 10, false)
	seed(1, "on-third", common.TokenStatusEnabled, -1, 10, false)
	seed(1, "off", common.TokenStatusDisabled, -1, 10, false)
	seed(1, "off-past", common.TokenStatusDisabled, past, 0, false)
	seed(1, "expired-stored", common.TokenStatusExpired, past, 10, false)
	seed(1, "expired-stale", common.TokenStatusEnabled, past, 10, false)
	seed(1, "expired-stale-empty", common.TokenStatusEnabled, past, 0, false)
	seed(1, "exhausted-stored", common.TokenStatusExhausted, -1, 0, false)
	seed(1, "exhausted-stale", common.TokenStatusEnabled, -1, 0, false)
	seed(1, "exhausted-negative", common.TokenStatusEnabled, future, -5, false)
	for status := common.TokenStatusEnabled; status <= common.TokenStatusExhausted; status++ {
		seed(2, fmt.Sprintf("other-user-%d", status), status, -1, 10, false)
	}

	type page struct {
		Items []tokenResponseItem `json:"items"`
		Total int                 `json:"total"`
	}
	endpoints := []struct {
		path    string
		handler gin.HandlerFunc
	}{
		{"/api/token/", GetAllTokens},
		{"/api/token/search", SearchTokens},
	}
	request := func(handler gin.HandlerFunc, target string) tokenAPIResponse {
		t.Helper()
		ctx, recorder := newAuthenticatedContext(t, http.MethodGet, target, nil, 1)
		handler(ctx)
		return decodeAPIResponse(t, recorder)
	}
	list := func(handler gin.HandlerFunc, target string) (string, int) {
		t.Helper()
		response := request(handler, target)
		if !response.Success {
			t.Fatalf("%s failed: %s", target, response.Message)
		}
		var result page
		if err := common.Unmarshal(response.Data, &result); err != nil {
			t.Fatalf("failed to decode %s: %v", target, err)
		}
		names := make([]string, 0, len(result.Items))
		for _, item := range result.Items {
			names = append(names, item.Name)
		}
		return strings.Join(names, ","), result.Total
	}

	// 默认按 id 倒序
	cases := []struct {
		query string
		names string
		total int
	}{
		{"p=1&size=20&status=1", "on-third,on-limited,on-unlimited", 3},
		{"p=1&size=20&status=2", "off-past,off", 2},
		{"p=1&size=20&status=3", "expired-stale-empty,expired-stale,expired-stored", 3},
		{"p=1&size=20&status=4", "exhausted-negative,exhausted-stale,exhausted-stored", 3},
		{"p=1&size=2&status=1", "on-third,on-limited", 3},
		{"p=2&size=2&status=1", "on-unlimited", 3},
		{"p=3&size=2&status=1", "", 3},
		{"p=1&size=2", "exhausted-negative,exhausted-stale", 11},
		{"p=1&size=2&status=", "exhausted-negative,exhausted-stale", 11},
	}
	for _, endpoint := range endpoints {
		for _, tc := range cases {
			names, total := list(endpoint.handler, endpoint.path+"?"+tc.query)
			if names != tc.names || total != tc.total {
				t.Errorf("%s?%s = [%s] total %d, want [%s] total %d",
					endpoint.path, tc.query, names, total, tc.names, tc.total)
			}
		}
		for _, invalid := range []string{"0", "5", "-1", "enabled", "1,2"} {
			if response := request(endpoint.handler, endpoint.path+"?p=1&size=20&status="+invalid); response.Success {
				t.Errorf("%s accepted invalid status %q", endpoint.path, invalid)
			}
		}
	}

	// 关键词与状态同时生效
	names, total := list(SearchTokens, "/api/token/search?p=1&size=20&keyword=%25stale%25&status=3")
	if names != "expired-stale-empty,expired-stale" || total != 2 {
		t.Errorf("keyword + status = [%s] total %d", names, total)
	}
}

func TestGetTokenMasksKeyInResponse(t *testing.T) {
	db := setupTokenControllerTestDB(t)
	token := seedToken(t, db, 1, "detail-token", "qrst1234uvwx5678")

	ctx, recorder := newAuthenticatedContext(t, http.MethodGet, "/api/token/"+strconv.Itoa(token.Id), nil, 1)
	ctx.Params = gin.Params{{Key: "id", Value: strconv.Itoa(token.Id)}}
	GetToken(ctx)

	response := decodeAPIResponse(t, recorder)
	if !response.Success {
		t.Fatalf("expected success response, got message: %s", response.Message)
	}

	var detail tokenResponseItem
	if err := common.Unmarshal(response.Data, &detail); err != nil {
		t.Fatalf("failed to decode token detail response: %v", err)
	}
	if detail.Key != token.GetMaskedKey() {
		t.Fatalf("expected masked detail key %q, got %q", token.GetMaskedKey(), detail.Key)
	}
	if strings.Contains(recorder.Body.String(), token.Key) {
		t.Fatalf("detail response leaked raw token key: %s", recorder.Body.String())
	}
}

func TestUpdateTokenMasksKeyInResponse(t *testing.T) {
	db := setupTokenControllerTestDB(t)
	seedTokenUser(t, db, 1, "default", nil)
	token := seedToken(t, db, 1, "editable-token", "yzab1234cdef5678")

	body := map[string]any{
		"id":                   token.Id,
		"name":                 "updated-token",
		"expired_time":         -1,
		"remain_quota":         100,
		"unlimited_quota":      true,
		"model_limits_enabled": false,
		"model_limits":         "",
		"group":                "default",
		"cross_group_retry":    false,
	}

	ctx, recorder := newAuthenticatedContext(t, http.MethodPut, "/api/token/", body, 1)
	UpdateToken(ctx)

	response := decodeAPIResponse(t, recorder)
	if !response.Success {
		t.Fatalf("expected success response, got message: %s", response.Message)
	}

	var detail tokenResponseItem
	if err := common.Unmarshal(response.Data, &detail); err != nil {
		t.Fatalf("failed to decode token update response: %v", err)
	}
	if detail.Key != token.GetMaskedKey() {
		t.Fatalf("expected masked update key %q, got %q", token.GetMaskedKey(), detail.Key)
	}
	if strings.Contains(recorder.Body.String(), token.Key) {
		t.Fatalf("update response leaked raw token key: %s", recorder.Body.String())
	}
}

func TestValidateTokenGroupForUserUsesAdditionalCustomerTiers(t *testing.T) {
	originalRatios := ratio_setting.GroupRatio2JSONString()
	originalUsable := setting.UserUsableGroups2JSONString()
	t.Cleanup(func() {
		_ = ratio_setting.UpdateGroupRatioByJSONString(originalRatios)
		_ = setting.UpdateUserUsableGroupsByJSONString(originalUsable)
	})
	_ = ratio_setting.UpdateGroupRatioByJSONString(`{"base":1,"vip_token":1,"svip_token":1}`)
	_ = setting.UpdateUserUsableGroupsByJSONString(`{"base":"Base"}`)
	testconfig.Set(t, "group_ratio_setting", map[string]string{
		"group_special_usable_group": testconfig.JSON(t, map[string]map[string]string{
			"VIP":  {"+:vip_token": "VIP token group"},
			"SVIP": {"+:svip_token": "SVIP token group"},
		}),
	})

	db := setupTokenControllerTestDB(t)
	seedTokenUser(t, db, 1, "VIP", []string{"SVIP"})

	if err := validateTokenGroupForUser(1, "vip_token"); err != nil {
		t.Fatalf("expected primary tier token group to pass, got %v", err)
	}
	if err := validateTokenGroupForUser(1, "svip_token"); err != nil {
		t.Fatalf("expected additional tier token group to pass, got %v", err)
	}
	if err := db.Model(&model.User{Id: 1}).Update("additional_customer_tiers", model.NewGroupList(nil)).Error; err != nil {
		t.Fatalf("failed to remove additional customer tier: %v", err)
	}
	if err := validateTokenGroupForUser(1, "svip_token"); err == nil {
		t.Fatal("expected token group to be rejected after its customer tier is removed")
	}
}

func TestGetTokenKeyRequiresOwnershipAndReturnsFullKey(t *testing.T) {
	db := setupTokenControllerTestDB(t)
	token := seedToken(t, db, 1, "owned-token", "owner1234token5678")

	authorizedCtx, authorizedRecorder := newAuthenticatedContext(t, http.MethodPost, "/api/token/"+strconv.Itoa(token.Id)+"/key", nil, 1)
	authorizedCtx.Params = gin.Params{{Key: "id", Value: strconv.Itoa(token.Id)}}
	GetTokenKey(authorizedCtx)

	authorizedResponse := decodeAPIResponse(t, authorizedRecorder)
	if !authorizedResponse.Success {
		t.Fatalf("expected authorized key fetch to succeed, got message: %s", authorizedResponse.Message)
	}

	var keyData tokenKeyResponse
	if err := common.Unmarshal(authorizedResponse.Data, &keyData); err != nil {
		t.Fatalf("failed to decode token key response: %v", err)
	}
	if keyData.Key != token.GetFullKey() {
		t.Fatalf("expected full key %q, got %q", token.GetFullKey(), keyData.Key)
	}

	unauthorizedCtx, unauthorizedRecorder := newAuthenticatedContext(t, http.MethodPost, "/api/token/"+strconv.Itoa(token.Id)+"/key", nil, 2)
	unauthorizedCtx.Params = gin.Params{{Key: "id", Value: strconv.Itoa(token.Id)}}
	GetTokenKey(unauthorizedCtx)

	unauthorizedResponse := decodeAPIResponse(t, unauthorizedRecorder)
	if unauthorizedResponse.Success {
		t.Fatalf("expected unauthorized key fetch to fail")
	}
	if strings.Contains(unauthorizedRecorder.Body.String(), token.Key) {
		t.Fatalf("unauthorized key response leaked raw token key: %s", unauthorizedRecorder.Body.String())
	}
}
