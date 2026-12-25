package i18n

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
)

// eflow: 子站、admin-api 和脚本直接展示 message。中文读者拿到控制台 zh.json 里的
// 译文，其他读者拿到英文；message_key / message_params 与上游一致，不随语言变。
func TestConsoleMessageFollowsReaderLanguage(t *testing.T) {
	require.NoError(t, Init())
	previous := consoleCatalogZhCN.Load()
	previousHook := common.LocalizeMessage
	t.Cleanup(func() {
		consoleCatalogZhCN.Store(previous)
		common.LocalizeMessage = previousHook
		common.DefaultLanguage = ""
	})
	require.NoError(t, SetConsoleCatalog([]byte(`{"translation":{
		"Channel {{name}} (#{{id}}) does not exist":"渠道 {{name}}（#{{ id }}）不存在",
		"Saved":"已保存",
		"{{count}} channels updated_other":"已更新 {{count}} 个渠道"
	}}`)))

	message := common.NewMessage("Channel {{name}} (#{{id}}) does not exist", map[string]any{"name": "{{id}}", "id": 7})
	for _, tc := range []struct {
		name            string
		acceptLanguage  string
		saved           string
		defaultLanguage string
		want            string
	}{
		{"chinese header", "zh-CN,zh;q=0.9", "", "", `{"success":false,"message":"渠道 {{id}}（#7）不存在","message_key":"Channel {{name}} (#{{id}}) does not exist","message_params":{"id":7,"name":"{{id}}"}}`},
		{"english header", "en-US", "", "zh-CN", `{"success":false,"message":"Channel {{id}} (#7) does not exist","message_key":"Channel {{name}} (#{{id}}) does not exist","message_params":{"id":7,"name":"{{id}}"}}`},
		{"saved language wins", "zh-CN", "en", "", `{"success":false,"message":"Channel {{id}} (#7) does not exist","message_key":"Channel {{name}} (#{{id}}) does not exist","message_params":{"id":7,"name":"{{id}}"}}`},
		{"nothing stated reads the default", "", "", "zh-CN", `{"success":false,"message":"渠道 {{id}}（#7）不存在","message_key":"Channel {{name}} (#{{id}}) does not exist","message_params":{"id":7,"name":"{{id}}"}}`},
		{"nothing stated without a default", "", "", "", `{"success":false,"message":"Channel {{id}} (#7) does not exist","message_key":"Channel {{name}} (#{{id}}) does not exist","message_params":{"id":7,"name":"{{id}}"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			common.DefaultLanguage = tc.defaultLanguage
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest("GET", "/api/channel/7", nil)
			if tc.acceptLanguage != "" {
				c.Request.Header.Set("Accept-Language", tc.acceptLanguage)
			}
			if tc.saved != "" {
				c.Set(string(constant.ContextKeyUserSetting), dto.UserSetting{Language: tc.saved})
			}
			common.ApiError(c, message)
			assert.JSONEq(t, tc.want, recorder.Body.String())
		})
	}

	zh := func() *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/api/channel/", nil)
		c.Request.Header.Set("Accept-Language", "zh-CN")
		return c
	}
	text, ok := LocalizeMessage(zh(), common.NewMessage("{{count}} channels updated", map[string]any{"count": 3}))
	assert.True(t, ok)
	assert.Equal(t, "已更新 3 个渠道", text)
	_, ok = LocalizeMessage(zh(), common.NewMessage("A key the console has no text for"))
	assert.False(t, ok)

	// 成功提示同样按读者语言渲染。
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest("PUT", "/api/option/", nil)
	c.Request.Header.Set("Accept-Language", "zh-CN")
	common.ApiSuccessT(c, "Saved", nil)
	assert.JSONEq(t, `{"success":true,"message":"已保存","message_key":"Saved","data":null}`, recorder.Body.String())
}

// The real web console zh locale must load; main registers it at startup.
func TestConsoleCatalogLoadsTheWebLocale(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "web", "src", "i18n", "locales", "zh.json"))
	require.NoError(t, err)
	previous := consoleCatalogZhCN.Load()
	previousHook := common.LocalizeMessage
	t.Cleanup(func() {
		consoleCatalogZhCN.Store(previous)
		common.LocalizeMessage = previousHook
	})
	require.NoError(t, SetConsoleCatalog(data))
	assert.NotEmpty(t, *consoleCatalogZhCN.Load())
}

var webConsoleLocales = []string{"en", "zh", "fr", "ja", "ru", "vi"}

var templatedConsoleKey = regexp.MustCompile(`^[A-Z][^%\n]*\{\{[a-z][A-Za-z0-9_]*\}\}`)

// eflow: 每条控制台消息（ApiErrorT / ApiSuccessT / NewMessage 的字面量 key）必须在
// 6 个前端语言文件里都有，否则控制台对该语言直接显示英文 key。
func TestWebConsoleMessagesHaveEveryTranslation(t *testing.T) {
	locales := make(map[string]map[string]string, len(webConsoleLocales))
	for _, lang := range webConsoleLocales {
		data, err := os.ReadFile(filepath.Join("..", "web", "src", "i18n", "locales", lang+".json"))
		require.NoError(t, err)
		var file struct {
			Translation map[string]string `json:"translation"`
		}
		require.NoError(t, json.Unmarshal(data, &file), lang)
		locales[lang] = file.Translation
	}

	keys := map[string][]string{}
	root := ".."
	skipDirs := map[string]bool{"web": true, "node_modules": true, "docs": true, "relaykit": true, "electron": true}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (skipDirs[d.Name()] || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			// 带 {{name}} 占位符、以大写英文开头的字面量按控制台消息 key 处理（覆盖经由结构体字段、
			// 函数参数间接传给 common.NewMessage 的 key，如 console_setting 的校验文案）。
			if literal, ok := node.(*ast.BasicLit); ok && literal.Kind == token.STRING {
				if key, err := strconv.Unquote(literal.Value); err == nil && templatedConsoleKey.MatchString(key) {
					keys[key] = append(keys[key], path)
				}
				return true
			}
			// eflow 约定：控制台消息常量以小写 msg 开头（如 middleware/auth.go 的 msgAuthNotLoggedIn）。
			if spec, ok := node.(*ast.ValueSpec); ok {
				for i, ident := range spec.Names {
					if len(ident.Name) > 3 && strings.HasPrefix(ident.Name, "msg") && ident.Name[3] >= 'A' && ident.Name[3] <= 'Z' && i < len(spec.Values) {
						if literal, ok := spec.Values[i].(*ast.BasicLit); ok && literal.Kind == token.STRING {
							if key, err := strconv.Unquote(literal.Value); err == nil {
								keys[key] = append(keys[key], path)
							}
						}
					}
				}
				return true
			}
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			var name string
			if ok {
				name = selector.Sel.Name
			} else if ident, isIdent := call.Fun.(*ast.Ident); isIdent {
				name = ident.Name
			}
			argIndex := -1
			switch name {
			case "NewMessage":
				argIndex = 0
			case "ApiErrorT", "ApiSuccessT":
				argIndex = 1
			case "LogPart":
				// eflow: 日志正文（model.LogPart）的第 2 个参数是控制台消息 key（other.content_parts）
				argIndex = 1
			case "writeSecurityStatusError":
				// eflow: controller 的安全校验错误，第 4 个参数是控制台消息
				argIndex = 3
			}
			if argIndex < 0 || len(call.Args) <= argIndex {
				return true
			}
			literal, ok := call.Args[argIndex].(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			key, err := strconv.Unquote(literal.Value)
			if err == nil {
				keys[key] = append(keys[key], path)
			}
			return true
		})
		return nil
	})
	require.NoError(t, err)

	var missing []string
	for key, paths := range keys {
		for _, lang := range webConsoleLocales {
			if value, ok := locales[lang][key]; !ok || value == "" {
				missing = append(missing, lang+": "+strconv.Quote(key)+" ("+paths[0]+")")
			}
		}
	}
	slices.Sort(missing)
	assert.Empty(t, missing, "web console messages without a translation:\n%s", strings.Join(missing, "\n"))
}
