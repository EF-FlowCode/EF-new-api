package common

import (
	"fmt"
	"io"
	"maps"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"

	"eflow.local/new-api/constant"
	"eflow.local/new-api/relaykit/relayconvert/kitutil"
	"github.com/pkg/errors"

	"github.com/gin-gonic/gin"
)

const KeyRequestBody = "key_request_body"
const KeyBodyStorage = "key_body_storage"
const keyBodyReadError = "key_body_read_error"

var ErrRequestBodyTooLarge = errors.New("request body too large")

// eflow: RequestBodyLimitMB 返回当前请求体上限（MB）。operation_setting 会替换为后台配置的读取，
// 未替换时（如本包测试）读环境变量 MAX_REQUEST_BODY_MB。
var RequestBodyLimitMB = func() int { return constant.MaxRequestBodyMB }

func IsRequestBodyTooLargeError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrRequestBodyTooLarge) {
		return true
	}
	var mbe *http.MaxBytesError
	return errors.As(err, &mbe)
}

func GetRequestBody(c *gin.Context) (io.Seeker, error) {
	// 首先检查是否有 BodyStorage 缓存
	if storage, exists := c.Get(KeyBodyStorage); exists && storage != nil {
		if bs, ok := storage.(BodyStorage); ok {
			if _, err := bs.Seek(0, io.SeekStart); err != nil {
				return nil, fmt.Errorf("failed to seek body storage: %w", err)
			}
			return bs, nil
		}
	}

	// 检查旧的缓存方式
	cached, exists := c.Get(KeyRequestBody)
	if exists && cached != nil {
		if b, ok := cached.([]byte); ok {
			bs, err := CreateBodyStorage(b)
			if err != nil {
				return nil, err
			}
			c.Set(KeyBodyStorage, bs)
			return bs, nil
		}
	}

	// A failed read has consumed and closed the body. Later readers get the
	// same error instead of "http: invalid Read on closed Body".
	if readErr, failed := c.Get(keyBodyReadError); failed {
		return nil, readErr.(error)
	}

	maxMB := RequestBodyLimitMB()
	if maxMB <= 0 {
		maxMB = 128 // 默认 128MB
	}
	maxBytes := int64(maxMB) << 20

	contentLength := c.Request.ContentLength

	// 使用新的存储系统
	storage, err := CreateBodyStorageFromReader(c.Request.Body, contentLength, maxBytes)
	_ = c.Request.Body.Close()

	if err != nil {
		if IsRequestBodyTooLargeError(err) {
			err = errors.Wrap(ErrRequestBodyTooLarge, fmt.Sprintf("request body exceeds %d MB", maxMB))
		}
		c.Set(keyBodyReadError, err)
		return nil, err
	}

	// 缓存存储对象
	c.Set(KeyBodyStorage, storage)

	return storage, nil
}

// GetBodyStorage 获取请求体存储对象（用于需要多次读取的场景）
func GetBodyStorage(c *gin.Context) (BodyStorage, error) {
	seeker, err := GetRequestBody(c)
	if err != nil {
		return nil, err
	}
	bs, ok := seeker.(BodyStorage)
	if !ok {
		return nil, errors.New("unexpected body storage type")
	}
	return bs, nil
}

// CleanupBodyStorage 清理请求体存储（应在请求结束时调用）
func CleanupBodyStorage(c *gin.Context) {
	if storage, exists := c.Get(KeyBodyStorage); exists && storage != nil {
		if bs, ok := storage.(BodyStorage); ok {
			bs.Close()
		}
		c.Set(KeyBodyStorage, nil)
	}
}

func UnmarshalBodyReusable(c *gin.Context, v any) error {
	storage, err := GetBodyStorage(c)
	if err != nil {
		return err
	}
	contentType := c.Request.Header.Get("Content-Type")

	switch {
	case strings.HasPrefix(contentType, "application/json"):
		if storage.IsDisk() {
			// Decode disk-backed JSON through a reader of its own instead of
			// materializing the payload (diskStorage.Bytes() reads the whole
			// file into the heap) or moving the shared storage cursor.
			reader, readErr := storage.NewReader()
			if readErr != nil {
				return readErr
			}
			defer reader.Close()
			err = DecodeJsonBody(reader, v)
		} else {
			requestBody, readErr := storage.Bytes()
			if readErr != nil {
				return readErr
			}
			err = Unmarshal(requestBody, v)
		}
	case strings.Contains(contentType, gin.MIMEPOSTForm):
		requestBody, readErr := storage.Bytes()
		if readErr != nil {
			return readErr
		}
		err = parseFormData(requestBody, v)
	case strings.Contains(contentType, gin.MIMEMultipartPOSTForm):
		err = parseMultipartFormData(c, v)
	}
	if err != nil {
		return err
	}
	// Reset request body
	if _, seekErr := storage.Seek(0, io.SeekStart); seekErr != nil {
		return seekErr
	}
	c.Request.Body = io.NopCloser(storage)
	return nil
}

func SetContextKey(c *gin.Context, key constant.ContextKey, value any) {
	c.Set(string(key), value)
}

func GetContextKey(c *gin.Context, key constant.ContextKey) (any, bool) {
	return c.Get(string(key))
}

func GetContextKeyString(c *gin.Context, key constant.ContextKey) string {
	return c.GetString(string(key))
}

func GetContextKeyInt(c *gin.Context, key constant.ContextKey) int {
	return c.GetInt(string(key))
}

func GetContextKeyBool(c *gin.Context, key constant.ContextKey) bool {
	return c.GetBool(string(key))
}

func GetContextKeyStringSlice(c *gin.Context, key constant.ContextKey) []string {
	return c.GetStringSlice(string(key))
}

func GetContextKeyStringMap(c *gin.Context, key constant.ContextKey) map[string]any {
	return c.GetStringMap(string(key))
}

func GetContextKeyTime(c *gin.Context, key constant.ContextKey) time.Time {
	return c.GetTime(string(key))
}

func GetContextKeyType[T any](c *gin.Context, key constant.ContextKey) (T, bool) {
	if value, ok := c.Get(string(key)); ok {
		if v, ok := value.(T); ok {
			return v, true
		}
	}
	var t T
	return t, false
}

// ApiError responds with err's text. When err is or wraps a *Message, the
// response also carries message_key and message_params for the web console.
func ApiError(c *gin.Context, err error) {
	ApiErrorStatus(c, http.StatusOK, err)
}

// ApiErrorStatus is ApiError with another HTTP status. fields adds response
// fields such as a stable error code or data.
func ApiErrorStatus(c *gin.Context, status int, err error, fields ...gin.H) {
	// 网络诊断可能只出现在参数里。保留“已入账但刷新失败”等业务结果，
	// 渲染前单独脱敏参数，不改动原始错误或调用者提供的参数。
	if msg, ok := err.(*Message); ok && msg != nil {
		params := maps.Clone(msg.Params)
		for k, v := range params {
			if text, ok := v.(string); ok {
				params[k] = PublicErrorText(text)
			}
		}
		err = NewMessage(PublicErrorText(msg.Key), params)
	} else if kitutil.IsNetworkError(err) {
		err = NewMessage(kitutil.NetworkErrorMessage)
	}
	body := gin.H{
		"success": false,
		"message": err.Error(),
	}
	var message *Message
	if errors.As(err, &message) {
		maps.Copy(body, message.Fields())
		// eflow: message 按读者语言渲染，子站和脚本直接展示它（见 i18n/console.go）。
		if err.Error() == message.Error() {
			body["message"] = localizedMessageText(c, message)
		}
	}
	for _, extra := range fields {
		maps.Copy(body, extra)
	}
	if id := c.GetString(RequestIdKey); id != "" {
		body["request_id"] = id
	}
	// A translated message also exposes interpolations separately. Project
	// both representations without changing the error used by the caller.
	payload, encodeErr := Marshal(body)
	if encodeErr != nil {
		c.JSON(status, gin.H{"success": false, "message": "Request failed", "request_id": c.GetString(RequestIdKey)})
		return
	}
	c.Data(status, "application/json; charset=utf-8", []byte(PublicErrorFieldsJSON(string(payload))))
}

// LocalizeMessage renders a web console message in the language of the reader
// of the request; ok is false when the English text should be kept. Set by
// the i18n package once the web console's zh locale is registered.
var LocalizeMessage func(c *gin.Context, m *Message) (string, bool)

func localizedMessageText(c *gin.Context, m *Message) string {
	if LocalizeMessage != nil {
		if text, ok := LocalizeMessage(c, m); ok {
			return text
		}
	}
	return m.Error()
}

// ApiErrorT responds with a web console message; key is the English source
// text, which the web console translates with params.
func ApiErrorT(c *gin.Context, key string, params ...map[string]any) {
	ApiError(c, NewMessage(key, params...))
}

// ApiSuccessT is the success counterpart of ApiErrorT.
func ApiSuccessT(c *gin.Context, key string, data any, params ...map[string]any) {
	message := NewMessage(key, params...)
	body := gin.H{
		"success": true,
		"message": localizedMessageText(c, message),
		"data":    data,
	}
	maps.Copy(body, message.Fields())
	c.JSON(http.StatusOK, body)
}

func ApiErrorMsg(c *gin.Context, msg string) {
	ApiError(c, errors.New(msg))
}

func ApiSuccess(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    data,
	})
}

// ApiErrorI18n returns a translated error message based on the user's language preference
// key is the i18n message key, args is optional template data
func ApiErrorI18n(c *gin.Context, key string, args ...map[string]any) {
	msg := TranslateMessage(c, key, args...)
	ApiErrorMsg(c, msg)
}

// ApiSuccessI18n returns a translated success message based on the user's language preference
func ApiSuccessI18n(c *gin.Context, key string, data any, args ...map[string]any) {
	msg := TranslateMessage(c, key, args...)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": msg,
		"data":    data,
	})
}

// TranslateMessage is a helper function that calls i18n.T
// This function is defined here to avoid circular imports
// The actual implementation will be set during init
var TranslateMessage func(c *gin.Context, key string, args ...map[string]any) string

func init() {
	// Default implementation that returns the key as-is
	// This will be replaced by i18n.T during i18n initialization
	TranslateMessage = func(c *gin.Context, key string, args ...map[string]any) string {
		c.Header("X-Translate-id", "d5e7afdfc7f03414b941f9c1e7096be9966510e7")
		return key
	}
}

func ParseMultipartFormReusable(c *gin.Context) (*multipart.Form, error) {
	storage, err := GetBodyStorage(c)
	if err != nil {
		return nil, err
	}

	// Use the original Content-Type saved on first call to avoid boundary
	// mismatch when callers overwrite c.Request.Header after multipart rebuild.
	var contentType string
	if saved, ok := c.Get("_original_multipart_ct"); ok {
		contentType = saved.(string)
	} else {
		contentType = c.Request.Header.Get("Content-Type")
		c.Set("_original_multipart_ct", contentType)
	}
	boundary, err := parseBoundary(contentType)
	if err != nil {
		return nil, err
	}

	// Stream the parts from a reader of its own: a disk-cached upload is not
	// read back into memory, and files above the memory limit spill to temp
	// files as multipart.ReadForm does.
	body, err := storage.NewReader()
	if err != nil {
		return nil, err
	}
	defer body.Close()
	reader := multipart.NewReader(body, boundary)
	form, err := reader.ReadForm(multipartMemoryLimit())
	if err != nil {
		return nil, err
	}

	// Reset request body
	if _, seekErr := storage.Seek(0, io.SeekStart); seekErr != nil {
		_ = form.RemoveAll()
		return nil, seekErr
	}
	c.Request.Body = io.NopCloser(storage)
	return form, nil
}

func processFormMap(formMap map[string]any, v any) error {
	jsonData, err := Marshal(formMap)
	if err != nil {
		return err
	}

	err = Unmarshal(jsonData, v)
	if err != nil {
		return err
	}

	return nil
}

// FormModelField is the only form field that names the model. eflow: form
// fields are decoded through encoding/json, which would also read "Model" or
// "MODEL" into a model field; OpenAI and PostForm.Get (image edits) read the
// exact lower-case name only, so other spellings are dropped before decoding
// and every form reader agrees on the model.
const FormModelField = "model"

func formFieldIgnored(key string) bool {
	return key != FormModelField && strings.EqualFold(key, FormModelField)
}

func formValuesToMap(values map[string][]string) map[string]any {
	formMap := make(map[string]any, len(values))
	for key, vals := range values {
		if formFieldIgnored(key) {
			continue
		}
		if len(vals) == 1 {
			formMap[key] = vals[0]
		} else {
			formMap[key] = vals
		}
	}
	return formMap
}

func parseFormData(data []byte, v any) error {
	values, err := url.ParseQuery(string(data))
	if err != nil {
		return err
	}
	return processFormMap(formValuesToMap(values), v)
}

func parseMultipartFormData(c *gin.Context, v any) error {
	form, err := ParseMultipartFormReusable(c)
	if err != nil {
		if errors.Is(err, errBoundaryNotFound) {
			// Fallback to JSON
			storage, err := GetBodyStorage(c)
			if err != nil {
				return err
			}
			reader, err := storage.NewReader()
			if err != nil {
				return err
			}
			defer reader.Close()
			return DecodeJsonBody(reader, v)
		}
		return err
	}
	defer form.RemoveAll()
	return processFormMap(formValuesToMap(form.Value), v)
}

var errBoundaryNotFound = errors.New("multipart boundary not found")

// parseBoundary extracts the multipart boundary from the Content-Type header using mime.ParseMediaType
func parseBoundary(contentType string) (string, error) {
	if contentType == "" {
		return "", errBoundaryNotFound
	}
	// Boundary-UUID / boundary-------xxxxxx
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return "", err
	}
	boundary, ok := params["boundary"]
	if !ok || boundary == "" {
		return "", errBoundaryNotFound
	}
	return boundary, nil
}

// multipartMemoryLimit returns the configured multipart memory limit in bytes
func multipartMemoryLimit() int64 {
	limitMB := constant.MaxFileDownloadMB
	if limitMB <= 0 {
		limitMB = 32
	}
	return int64(limitMB) << 20
}
