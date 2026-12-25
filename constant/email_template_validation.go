package constant

import (
	"fmt"
	"regexp"
	"strings"
)

var emailTemplatePlaceholder = regexp.MustCompile(`\{\{\s*([a-z_][a-z0-9_]*)\s*\}\}`)

// EmailTemplateError 是邮件模板校验错误，给控制台的消息。constant 不能引用 common
// （common 依赖 constant），所以这里只存英文原文 Key（控制台语言文件的 key）和参数，
// 由调用方用 common.NewMessage(Key, Params) 转成控制台消息。
type EmailTemplateError struct {
	Key    string
	Params map[string]any
}

// Error 渲染英文原文，与 common.Message 相同：一次替换，参数里的 {{name}} 原样保留。
func (e *EmailTemplateError) Error() string {
	pairs := make([]string, 0, len(e.Params)*2)
	for name, value := range e.Params {
		pairs = append(pairs, "{{"+name+"}}", fmt.Sprint(value))
	}
	return strings.NewReplacer(pairs...).Replace(e.Key)
}

// ValidateEmailTemplateField 只校验使用纯文本变量的新模板；空值表示恢复默认。
// 旧模板的 HTML 片段和未知占位符语义保持不变。
func ValidateEmailTemplateField(spec EmailTemplateSpec, field, value string) error {
	if !spec.PlainTextVariables || value == "" {
		return nil
	}
	template := map[string]any{"template": spec.Name}
	if strings.TrimSpace(value) == "" {
		if field == "subject" {
			return &EmailTemplateError{Key: "Email template {{template}}: the subject cannot contain only whitespace", Params: template}
		}
		return &EmailTemplateError{Key: "Email template {{template}}: the body cannot contain only whitespace", Params: template}
	}
	if field == "subject" && strings.ContainsAny(value, "\r\n") {
		return &EmailTemplateError{Key: "Email template {{template}}: the subject cannot contain line breaks", Params: template}
	}
	allowed := make(map[string]bool, len(spec.Variables))
	for _, variable := range spec.Variables {
		allowed[variable.Name] = true
	}
	seen := make(map[string]bool)
	for _, match := range emailTemplatePlaceholder.FindAllStringSubmatch(value, -1) {
		if !allowed[match[1]] {
			return &EmailTemplateError{Key: "Email template {{template}} contains an unknown variable {{variable}}",
				Params: map[string]any{"template": spec.Name, "variable": "{{" + match[1] + "}}"}}
		}
		seen[match[1]] = true
	}
	// 单个花括号允许用于 CSS，未匹配的双花括号及嵌套花括号拒绝。
	malformed := &EmailTemplateError{Key: "Email template {{template}} has a malformed variable. Write variables as {{example}}",
		Params: map[string]any{"template": spec.Name, "example": "{{name}}"}}
	if strings.Contains(value, "{{{") || strings.Contains(value, "}}}") {
		return malformed
	}
	rest := emailTemplatePlaceholder.ReplaceAllString(value, "")
	if strings.Contains(rest, "{{") || strings.Contains(rest, "}}") {
		return malformed
	}
	if field == "body" {
		for _, name := range spec.RequiredBodyVariables {
			if !seen[name] {
				return &EmailTemplateError{Key: "Email template {{template}}: the body must contain {{variable}}",
					Params: map[string]any{"template": spec.Name, "variable": "{{" + name + "}}"}}
			}
		}
	}
	return nil
}

func ValidateEmailTemplateOption(key, value string) error {
	if !strings.HasPrefix(key, EmailTemplateOptionPrefix) {
		return nil
	}
	templateKey, field, ok := strings.Cut(strings.TrimPrefix(key, EmailTemplateOptionPrefix), ".")
	if !ok || (field != "subject" && field != "body") {
		return nil
	}
	if spec, found := FindEmailTemplateSpec(templateKey); found {
		return ValidateEmailTemplateField(spec, field, value)
	}
	return nil
}
