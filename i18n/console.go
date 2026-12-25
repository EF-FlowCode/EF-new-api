package i18n

import (
	"fmt"
	"regexp"
	"strings"
	"sync/atomic"

	"github.com/gin-gonic/gin"

	"eflow.local/new-api/common"
)

// eflow: 控制台消息（common.Message）的 message 字段兼容层。
//
// 上游让 message 恒为英文，由控制台读 message_key 自己翻译。eflow 的子站
// （image-web 等）、admin-api 和脚本直接展示 new-api 接口的 message，过去对
// 中文读者一直是中文；为了不让它们变成英文，这里按读者语言把 message 渲染成
// 中文。译文就是控制台自己的 web/src/i18n/locales/zh.json（main 包 go:embed
// 后注册），不另维护一份后端表。查不到的 key 仍返回英文。

var consoleCatalogZhCN atomic.Pointer[map[string]string]

// SetConsoleCatalog registers the web console's zh locale file (the JSON of
// web/src/i18n/locales/zh.json) for rendering common.Message text in Chinese.
func SetConsoleCatalog(data []byte) error {
	var file struct {
		Translation map[string]string `json:"translation"`
	}
	if err := common.Unmarshal(data, &file); err != nil {
		return err
	}
	catalog := file.Translation
	consoleCatalogZhCN.Store(&catalog)
	common.LocalizeMessage = LocalizeMessage
	return nil
}

// consoleLang is the language a web console message is rendered in for the
// reader of c: the stated language, or DEFAULT_LANGUAGE when none.
func consoleLang(c *gin.Context) string {
	lang := StatedLang(c)
	if lang == "" {
		if common.DefaultLanguage == "" {
			return LangEn
		}
		lang = normalizeLang(common.DefaultLanguage)
	}
	return lang
}

// LocalizeMessage renders m in the language of the reader of c. ok is false
// when the reader reads English or the catalog has no text for m.Key; the
// caller then keeps m.Error().
func LocalizeMessage(c *gin.Context, m *common.Message) (string, bool) {
	if m == nil || consoleLang(c) != LangZhCN {
		return "", false
	}
	return renderConsoleText(m)
}

func renderConsoleText(m *common.Message) (string, bool) {
	catalogPtr := consoleCatalogZhCN.Load()
	if catalogPtr == nil {
		return "", false
	}
	catalog := *catalogPtr
	text, ok := catalog[m.Key]
	if !ok {
		// i18next 复数：中文只有 _other 一种形式。
		if _, hasCount := m.Params["count"]; hasCount {
			text, ok = catalog[m.Key+"_other"]
		}
	}
	if !ok || text == "" {
		return "", false
	}
	return interpolateConsoleText(text, m.Params), true
}

// i18next 占位符：{{name}}、{{ name }}、{{name, format}}。
var consolePlaceholder = regexp.MustCompile(`{{\s*([A-Za-z0-9_.]+)\s*(?:,[^}]*)?}}`)

func interpolateConsoleText(text string, params map[string]any) string {
	if len(params) == 0 || !strings.Contains(text, "{{") {
		return text
	}
	return consolePlaceholder.ReplaceAllStringFunc(text, func(match string) string {
		name := consolePlaceholder.FindStringSubmatch(match)[1]
		value, ok := params[name]
		if !ok {
			return match
		}
		return fmt.Sprint(value)
	})
}
