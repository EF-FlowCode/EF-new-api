package controller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/model"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 上游地址
const (
	upstreamModelsURL  = "https://basellm.github.io/llm-metadata/api/newapi/models.json"
	upstreamVendorsURL = "https://basellm.github.io/llm-metadata/api/newapi/vendors.json"
)

func normalizeLocale(locale string) (string, bool) {
	l := strings.ToLower(strings.TrimSpace(locale))
	switch l {
	case "zh", "zh-cn":
		return "zh-CN", true
	case "zh-tw":
		return "zh-TW", true
	case "en", "ja":
		return l, true
	default:
		return "", false
	}
}

func getUpstreamBase() string {
	return common.GetEnvOrDefaultString("SYNC_UPSTREAM_BASE", "https://basellm.github.io/llm-metadata")
}

// upstreamModelsFetchError 是拉取上游模型元数据失败时给控制台的消息。
func upstreamModelsFetchError(err error) *common.Message {
	return common.NewMessage("Failed to fetch upstream models: {{error}}", map[string]any{"error": err.Error()})
}

func getUpstreamURLs(locale string) (modelsURL, vendorsURL string) {
	base := strings.TrimRight(getUpstreamBase(), "/")
	if l, ok := normalizeLocale(locale); ok && l != "" {
		return fmt.Sprintf("%s/api/i18n/%s/newapi/models.json", base, l),
			fmt.Sprintf("%s/api/i18n/%s/newapi/vendors.json", base, l)
	}
	return fmt.Sprintf("%s/api/newapi/models.json", base), fmt.Sprintf("%s/api/newapi/vendors.json", base)
}

type upstreamEnvelope[T any] struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    []T    `json:"data"`
}

type upstreamModel struct {
	Description string          `json:"description"`
	Endpoints   json.RawMessage `json:"endpoints"`
	Icon        string          `json:"icon"`
	ModelName   string          `json:"model_name"`
	NameRule    int             `json:"name_rule"`
	Status      int             `json:"status"`
	Tags        string          `json:"tags"`
	VendorName  string          `json:"vendor_name"`
}

type upstreamVendor struct {
	Description string `json:"description"`
	Icon        string `json:"icon"`
	Name        string `json:"name"`
	Status      int    `json:"status"`
}

var (
	etagCache  = make(map[string]string)
	bodyCache  = make(map[string][]byte)
	cacheMutex sync.RWMutex
)

type overwriteField struct {
	ModelName string   `json:"model_name"`
	Fields    []string `json:"fields"`
}

type syncRequest struct {
	PreviewHash string           `json:"preview_hash"`
	Confirmed   bool             `json:"confirmed"`
	Overwrite   []overwriteField `json:"overwrite"`
	Locale      string           `json:"locale"`
}

func newHTTPClient() *http.Client {
	timeoutSec := common.GetEnvOrDefault("SYNC_HTTP_TIMEOUT_SECONDS", 10)
	dialer := &net.Dialer{Timeout: time.Duration(timeoutSec) * time.Second}
	transport := &http.Transport{
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   time.Duration(timeoutSec) * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ResponseHeaderTimeout: time.Duration(timeoutSec) * time.Second,
	}
	if common.TLSInsecureSkipVerify {
		transport.TLSClientConfig = common.InsecureTLSConfig.Clone()
	}
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			host = addr
		}
		if strings.HasSuffix(host, "github.io") {
			if conn, err := dialer.DialContext(ctx, "tcp4", addr); err == nil {
				return conn, nil
			}
			return dialer.DialContext(ctx, "tcp6", addr)
		}
		return dialer.DialContext(ctx, network, addr)
	}
	return &http.Client{Transport: transport}
}

var (
	httpClientOnce sync.Once
	httpClient     *http.Client
)

func getHTTPClient() *http.Client {
	httpClientOnce.Do(func() {
		httpClient = newHTTPClient()
	})
	return httpClient
}

func fetchJSON[T any](ctx context.Context, url string, out *upstreamEnvelope[T]) error {
	var lastErr error
	attempts := max(common.GetEnvOrDefault("SYNC_HTTP_RETRY", 3), 1)
	baseDelay := 200 * time.Millisecond
	maxMB := common.GetEnvOrDefault("SYNC_HTTP_MAX_MB", 10)
	maxBytes := int64(maxMB) << 20
	for attempt := range attempts {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err
		}
		// ETag conditional request
		cacheMutex.RLock()
		if et := etagCache[url]; et != "" {
			req.Header.Set("If-None-Match", et)
		}
		cacheMutex.RUnlock()

		resp, err := getHTTPClient().Do(req)
		if err != nil {
			lastErr = err
			// backoff with jitter
			sleep := baseDelay * time.Duration(1<<attempt)
			jitter := time.Duration(rand.Intn(150)) * time.Millisecond
			time.Sleep(sleep + jitter)
			continue
		}
		func() {
			defer resp.Body.Close()
			switch resp.StatusCode {
			case http.StatusOK:
				// read body into buffer for caching and flexible decode
				limited := io.LimitReader(resp.Body, maxBytes)
				buf, err := io.ReadAll(limited)
				if err != nil {
					lastErr = err
					return
				}
				// cache body and ETag
				cacheMutex.Lock()
				if et := resp.Header.Get("ETag"); et != "" {
					etagCache[url] = et
				}
				bodyCache[url] = buf
				cacheMutex.Unlock()

				// Try decode as envelope first
				if err := json.Unmarshal(buf, out); err != nil {
					// Try decode as pure array
					var arr []T
					if err2 := json.Unmarshal(buf, &arr); err2 != nil {
						lastErr = err
						return
					}
					out.Success = true
					out.Data = arr
					out.Message = ""
				} else {
					if !out.Success && len(out.Data) == 0 && out.Message == "" {
						out.Success = true
					}
				}
				lastErr = nil
			case http.StatusNotModified:
				// use cache
				cacheMutex.RLock()
				buf := bodyCache[url]
				cacheMutex.RUnlock()
				if len(buf) == 0 {
					lastErr = errors.New("cache miss for 304 response")
					return
				}
				if err := json.Unmarshal(buf, out); err != nil {
					var arr []T
					if err2 := json.Unmarshal(buf, &arr); err2 != nil {
						lastErr = err
						return
					}
					out.Success = true
					out.Data = arr
					out.Message = ""
				} else {
					if !out.Success && len(out.Data) == 0 && out.Message == "" {
						out.Success = true
					}
				}
				lastErr = nil
			default:
				lastErr = errors.New(resp.Status)
			}
		}()
		if lastErr == nil {
			return nil
		}
		sleep := baseDelay * time.Duration(1<<attempt)
		jitter := time.Duration(rand.Intn(150)) * time.Millisecond
		time.Sleep(sleep + jitter)
	}
	return lastErr
}

func SyncUpstreamModels(c *gin.Context) {
	var req syncRequest
	if err := c.ShouldBindJSON(&req); err != nil || !req.Confirmed || req.PreviewHash == "" {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	syncModelMetadata(c, req, true)
}

func SyncUpstreamPreview(c *gin.Context) {
	syncModelMetadata(c, syncRequest{Locale: c.Query("locale")}, false)
}

func syncModelMetadata(c *gin.Context, req syncRequest, apply bool) {
	// 1) 拉取上游数据
	timeoutSec := common.GetEnvOrDefault("SYNC_HTTP_TIMEOUT_SECONDS", 15)
	ctx, cancel := context.WithTimeout(c.Request.Context(), time.Duration(timeoutSec)*time.Second)
	defer cancel()

	locale := req.Locale
	modelsURL, vendorsURL := getUpstreamURLs(locale)

	var vendorsEnv upstreamEnvelope[upstreamVendor]
	var modelsEnv upstreamEnvelope[upstreamModel]
	var fetchErr error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_ = fetchJSON(ctx, vendorsURL, &vendorsEnv)
	}()
	go func() {
		defer wg.Done()
		if err := fetchJSON(ctx, modelsURL, &modelsEnv); err != nil {
			fetchErr = err
		}
	}()
	wg.Wait()
	if fetchErr != nil {
		common.ApiErrorStatus(c, http.StatusOK, upstreamModelsFetchError(fetchErr), gin.H{"locale": locale, "source_urls": gin.H{"models_url": modelsURL, "vendors_url": vendorsURL}})
		return
	}

	vendorByName := make(map[string]upstreamVendor)
	for _, v := range vendorsEnv.Data {
		if v.Name != "" {
			vendorByName[v.Name] = v
		}
	}
	modelByName := make(map[string]upstreamModel)
	upstreamNames := make([]string, 0, len(modelsEnv.Data))
	for _, m := range modelsEnv.Data {
		if m.ModelName != "" {
			modelByName[m.ModelName] = m
			upstreamNames = append(upstreamNames, m.ModelName)
		}
	}

	sort.Strings(upstreamNames)
	var result gin.H
	err := model.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var err error
		result, err = syncModelMetadataTx(tx, c.GetInt("id"), req, apply, upstreamNames, modelByName, vendorByName)
		return err
	})
	if errors.Is(err, errStaleMetadata) {
		c.JSON(http.StatusOK, gin.H{"success": false, "reason": "stale_preview"})
		return
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if apply {
		model.RefreshPricing()
	}
	result["source"] = gin.H{"locale": locale, "models_url": modelsURL, "vendors_url": vendorsURL}
	common.ApiSuccess(c, result)
}

var errStaleMetadata = errors.New("model metadata preview has changed")

type metadataDiff struct {
	Field    string `json:"field"`
	Local    any    `json:"local"`
	Upstream any    `json:"upstream"`
	Fill     bool   `json:"fill"`
}
type metadataConflict struct {
	ModelName string         `json:"model_name"`
	Fields    []metadataDiff `json:"fields"`
}

// 上游的展示信息不能改写站点的接口地址。仅接受完整匹配本地协议表的声明。
func syncEndpoints(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		raw = json.RawMessage(text)
	}
	var endpoints map[string]json.RawMessage
	if json.Unmarshal(raw, &endpoints) != nil || len(endpoints) == 0 {
		return ""
	}
	for name, value := range endpoints {
		known, ok := common.GetDefaultEndpointInfo(constant.EndpointType(name))
		if !ok {
			return ""
		}
		var path string
		if json.Unmarshal(value, &path) != nil {
			var item common.EndpointInfo
			if json.Unmarshal(value, &item) != nil || (item.Method != "" && !strings.EqualFold(item.Method, known.Method)) {
				return ""
			}
			path = item.Path
		}
		if path != known.Path {
			return ""
		}
		endpoints[name], _ = json.Marshal(known)
	}
	canonical, _ := json.Marshal(endpoints)
	return string(canonical)
}

func metadataChanges(local model.Model, vendor string, up upstreamModel) []metadataDiff {
	var diff []metadataDiff
	add := func(field, old, next string, empty bool) {
		if strings.TrimSpace(next) != "" && strings.TrimSpace(old) != strings.TrimSpace(next) {
			diff = append(diff, metadataDiff{field, old, next, empty})
		}
	}
	add("description", local.Description, up.Description, strings.TrimSpace(local.Description) == "")
	add("icon", local.Icon, up.Icon, strings.TrimSpace(local.Icon) == "")
	add("tags", local.Tags, up.Tags, strings.TrimSpace(local.Tags) == "")
	add("vendor", vendor, up.VendorName, local.VendorID == 0)
	if next := syncEndpoints(up.Endpoints); next != "" && next != syncEndpoints(json.RawMessage(local.Endpoints)) {
		add("endpoints", local.Endpoints, next, strings.TrimSpace(local.Endpoints) == "")
	}
	// Status and matching rules affect visibility. Never infer approval from zero values.
	if local.NameRule != up.NameRule {
		diff = append(diff, metadataDiff{"name_rule", local.NameRule, up.NameRule, false})
	}
	if up.Status != 0 && up.Status != local.Status {
		diff = append(diff, metadataDiff{"status", local.Status, up.Status, false})
	}
	return diff
}

// Only the exact preview can be saved. Read official data before opening the transaction.
func syncModelMetadataTx(tx *gorm.DB, actor int, req syncRequest, apply bool, names []string, upstream map[string]upstreamModel, vendors map[string]upstreamVendor) (gin.H, error) {
	read := tx
	if apply {
		read = tx.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var rows []model.Model
	if err := read.Session(&gorm.Session{}).Where("model_name IN ?", names).Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	var enabled []string
	if err := tx.Model(&model.Ability{}).Where("enabled = ? AND model IN ?", true, names).Distinct("model").Order("model").Pluck("model", &enabled).Error; err != nil {
		return nil, err
	}
	var known []model.Vendor
	if err := read.Session(&gorm.Session{}).Order("id").Find(&known).Error; err != nil {
		return nil, err
	}
	vendorNames := map[int]string{}
	vendorIDs := map[string]int{}
	for _, v := range known {
		vendorNames[v.Id] = v.Name
		vendorIDs[v.Name] = v.Id
	}
	byName := map[string]model.Model{}
	conflicts := []metadataConflict{}
	for _, r := range rows {
		byName[r.ModelName] = r
		if r.SyncOfficial == 0 {
			continue
		}
		if fields := metadataChanges(r, vendorNames[r.VendorID], upstream[r.ModelName]); len(fields) > 0 {
			conflicts = append(conflicts, metadataConflict{r.ModelName, fields})
		}
	}
	missing := []string{}
	for _, name := range enabled {
		if _, exists := byName[name]; !exists && upstream[name].ModelName != "" {
			missing = append(missing, name)
		}
	}
	// Hash a deterministic representation of both sides including newly created rows.
	raw, err := json.Marshal([]any{actor, req.Locale, missing, conflicts, rows, upstream, vendors})
	if err != nil {
		return nil, err
	}
	digest := fmt.Sprintf("%x", common.Sha256Raw(raw))
	if !apply {
		return gin.H{"missing": missing, "conflicts": conflicts, "preview_hash": digest}, nil
	}
	if !req.Confirmed || req.PreviewHash != digest {
		return nil, errStaleMetadata
	}
	selected := map[string]map[string]bool{}
	for _, item := range req.Overwrite {
		if selected[item.ModelName] != nil {
			return nil, errStaleMetadata
		}
		selected[item.ModelName] = map[string]bool{}
		for _, f := range item.Fields {
			selected[item.ModelName][f] = true
		}
	}
	createdVendors := 0
	vendorID := func(name string) (int, error) {
		if strings.TrimSpace(name) == "" || vendorIDs[name] != 0 {
			return vendorIDs[name], nil
		}
		v := vendors[name]
		now := common.GetTimestamp()
		newVendor := model.Vendor{Name: name, Description: v.Description, Icon: v.Icon, Status: v.Status, CreatedTime: now, UpdatedTime: now}
		if err := tx.Create(&newVendor).Error; err != nil {
			return 0, err
		}
		vendorIDs[name] = newVendor.Id
		createdVendors++
		return newVendor.Id, nil
	}
	for _, name := range missing {
		up := upstream[name]
		id, err := vendorID(up.VendorName)
		if err != nil {
			return nil, err
		}
		// These models already have enabled channel bindings. Only create metadata.
		row := model.Model{ModelName: name, Description: up.Description, Tags: up.Tags, Icon: up.Icon, VendorID: id, Endpoints: syncEndpoints(up.Endpoints), NameRule: up.NameRule, Status: 1, SyncOfficial: 1}
		if err := row.InsertTx(tx); err != nil {
			return nil, err
		}
		if err := model.RecordMetadataChange(tx, actor, nil, &row); err != nil {
			return nil, err
		}
	}
	updated := []string{}
	for _, item := range conflicts {
		fields := selected[item.ModelName]
		if len(fields) == 0 {
			continue
		}
		before := byName[item.ModelName]
		next := before
		up := upstream[item.ModelName]
		for _, field := range item.Fields {
			if !fields[field.Field] {
				continue
			}
			delete(fields, field.Field)
			switch field.Field {
			case "description":
				next.Description = up.Description
			case "icon":
				next.Icon = up.Icon
			case "tags":
				next.Tags = up.Tags
			case "endpoints":
				next.Endpoints = syncEndpoints(up.Endpoints)
			case "vendor":
				id, err := vendorID(up.VendorName)
				if err != nil {
					return nil, err
				}
				next.VendorID = id
			case "status":
				next.Status = up.Status
			case "name_rule":
				next.NameRule = up.NameRule
			}
		}
		if len(fields) != 0 {
			return nil, errStaleMetadata
		}
		delete(selected, item.ModelName)
		if err := next.UpdateTx(tx); err != nil {
			return nil, err
		}
		if err := model.RecordMetadataChange(tx, actor, &before, &next); err != nil {
			return nil, err
		}
		updated = append(updated, item.ModelName)
	}
	if len(selected) > 0 {
		return nil, errStaleMetadata
	}
	return gin.H{"created_models": len(missing), "created_vendors": createdVendors, "updated_models": len(updated), "created_list": missing, "updated_list": updated, "skipped_models": []string{}}, nil
}
