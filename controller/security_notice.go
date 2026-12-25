package controller

import (
	"html"
	"strings"

	"eflow.local/new-api/common"
	"eflow.local/new-api/i18n"
	"eflow.local/new-api/internal/drainpool"
	"eflow.local/new-api/model"
	"eflow.local/new-api/oauth"
	"github.com/gin-gonic/gin"
)

// securityEvent is one account security change named in a notice. provider is
// the display name of the linked or unlinked sign-in account, if any.
type securityEvent struct {
	key      string
	provider string
}

// wechatProvider is replaced by the localized name of WeChat.
const wechatProvider = "wechat"

// notifySecurityChange tells the owner of userID, at the bound email address,
// about security changes that already succeeded.
func notifySecurityChange(c *gin.Context, userID int, events ...securityEvent) {
	if common.GetSMTPSettings().Server == "" {
		return
	}
	user, err := model.GetUserById(userID, false)
	if err != nil {
		common.SysError(common.LogText("account security notice for user %d: %s", userID, err.Error()))
		return
	}
	sendSecurityNotice(c, user, user.Email, events...)
}

// sendSecurityNotice sends one mail for all events in the background. It does
// not depend on the user's notification settings, never carries credentials,
// and only logs delivery failures.
func sendSecurityNotice(c *gin.Context, user *model.User, receiver string, events ...securityEvent) {
	receiver = strings.TrimSpace(receiver)
	if receiver == "" || len(events) == 0 || common.GetSMTPSettings().Server == "" {
		return
	}
	operator := c.GetInt("id")
	byAdmin := operator != 0 && operator != user.Id
	// The request states the reader's language only when the owner made it.
	lang := user.GetSetting().Language
	if lang == "" && !byAdmin {
		lang = i18n.StatedLang(c)
	}
	greeting, warning := i18n.MsgEmailSecurityGreeting, i18n.MsgEmailSecurityWarning
	if byAdmin {
		greeting, warning = i18n.MsgEmailSecurityAdminGreeting, i18n.MsgEmailSecurityAdminWarning
	}
	nameParams := map[string]any{"SystemName": common.GetBrandingSettings().SystemName}
	subject := i18n.Translate(lang, i18n.MsgEmailSecuritySubject, nameParams)
	var content strings.Builder
	content.WriteString("<p>" + i18n.Translate(lang, greeting, nameParams) + "</p><ul>")
	for _, event := range events {
		provider := event.provider
		if provider == wechatProvider {
			provider = i18n.Translate(lang, i18n.MsgEmailSecurityWeChat)
		}
		content.WriteString("<li>" + i18n.Translate(lang, event.key, map[string]any{"Provider": html.EscapeString(provider)}) + "</li>")
	}
	content.WriteString("</ul><p>" + i18n.Translate(lang, warning) + "</p>")
	userID := user.Id
	drainpool.Go(func() {
		if err := common.SendEmail(subject, receiver, content.String()); err != nil {
			common.SysError(common.LogText("account security notice for user %d: %s", userID, err.Error()))
		}
	})
}

// clearedBindingEvent names the change ClearBinding is about to make; ok is
// false when that sign-in method is not bound.
func clearedBindingEvent(user *model.User, bindingType string) (event securityEvent, ok bool) {
	bound := map[string]string{
		"email":    user.Email,
		"github":   user.GitHubId,
		"discord":  user.DiscordId,
		"oidc":     user.OidcId,
		"wechat":   user.WeChatId,
		"telegram": user.TelegramId,
		"linuxdo":  user.LinuxDOId,
	}[bindingType]
	if bindingType == "email" {
		return securityEvent{key: i18n.MsgEmailSecurityEmailRemoved}, bound != ""
	}
	name := bindingType
	if provider := oauth.GetProvider(bindingType); provider != nil {
		name = provider.GetName()
	}
	return securityEvent{key: i18n.MsgEmailSecurityLoginUnlinked, provider: name}, bound != ""
}

// customBindingEvent does the same for a custom OAuth binding.
func customBindingEvent(userID, providerID int) (event securityEvent, ok bool) {
	if _, err := model.GetUserOAuthBinding(userID, providerID); err != nil {
		return securityEvent{}, false
	}
	name := "OAuth"
	if provider, err := model.GetCustomOAuthProviderById(providerID); err == nil {
		name = provider.Name
	}
	return securityEvent{key: i18n.MsgEmailSecurityLoginUnlinked, provider: name}, true
}
