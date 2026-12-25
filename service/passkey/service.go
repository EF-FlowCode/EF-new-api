package passkey

import (
	"eflow.local/new-api/model"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/setting/system_setting"

	"github.com/go-webauthn/webauthn/protocol"
	webauthn "github.com/go-webauthn/webauthn/webauthn"
)

const (
	RegistrationSessionKey = "passkey_registration_session"
	LoginSessionKey        = "passkey_login_session"
	VerifySessionKey       = "passkey_verify_session"
)

// BuildWebAuthn constructs a WebAuthn instance using the current passkey settings and request context.
func BuildWebAuthn(r *http.Request) (*webauthn.WebAuthn, error) {
	settings := system_setting.GetPasskeySettings()
	branding := common.GetBrandingSettings()
	if settings == nil {
		return nil, common.NewMessage("Passkey settings not found")
	}

	displayName := strings.TrimSpace(settings.RPDisplayName)
	if displayName == "" {
		displayName = branding.SystemName
	}

	origins, err := resolveOrigins(r, settings)
	if err != nil {
		return nil, err
	}

	rpID, err := resolveRPID(r, settings, origins)
	if err != nil {
		return nil, err
	}

	selection := protocol.AuthenticatorSelection{
		ResidentKey:        protocol.ResidentKeyRequirementRequired,
		RequireResidentKey: protocol.ResidentKeyRequired(),
		UserVerification:   protocol.UserVerificationRequirement(settings.UserVerification),
	}
	if selection.UserVerification == "" {
		selection.UserVerification = protocol.VerificationPreferred
	}
	if attachment := strings.TrimSpace(settings.AttachmentPreference); attachment != "" {
		selection.AuthenticatorAttachment = protocol.AuthenticatorAttachment(attachment)
	}

	config := &webauthn.Config{
		RPID:                   rpID,
		RPDisplayName:          displayName,
		RPOrigins:              origins,
		AuthenticatorSelection: selection,
		Debug:                  common.DebugEnabled,
		Timeouts: webauthn.TimeoutsConfig{
			Login: webauthn.TimeoutConfig{
				Enforce:    true,
				Timeout:    2 * time.Minute,
				TimeoutUVD: 2 * time.Minute,
			},
			Registration: webauthn.TimeoutConfig{
				Enforce:    true,
				Timeout:    2 * time.Minute,
				TimeoutUVD: 2 * time.Minute,
			},
		},
	}

	return webauthn.New(config)
}

func resolveOrigins(r *http.Request, settings *system_setting.PasskeySettings) ([]string, error) {
	originsStr := strings.TrimSpace(settings.Origins)
	if originsStr != "" {
		originList := strings.Split(originsStr, ",")
		origins := make([]string, 0, len(originList))
		for _, origin := range originList {
			trimmed := strings.TrimSpace(origin)
			if trimmed == "" {
				continue
			}
			if !settings.AllowInsecureOrigin && strings.HasPrefix(strings.ToLower(trimmed), "http://") {
				return nil, common.NewMessage("Passkey does not allow the insecure origin {{origin}}", map[string]any{"origin": trimmed})
			}
			origins = append(origins, trimmed)
		}
		if len(origins) == 0 {
			// 如果配置了Origins但过滤后为空，使用自动推导
			goto autoDetect
		}
		return origins, nil
	}

autoDetect:
	scheme := detectScheme(r)
	if scheme == "http" && !settings.AllowInsecureOrigin && r.Host != "localhost" && r.Host != "127.0.0.1" && !strings.HasPrefix(r.Host, "127.0.0.1:") && !strings.HasPrefix(r.Host, "localhost:") {
		return nil, common.NewMessage("Passkey only supports HTTPS, current access: {{origin}}. Allow insecure origins in the Passkey settings or configure HTTPS", map[string]any{"origin": scheme + "://" + r.Host})
	}
	// 优先使用请求的完整Host（包含端口）
	host := r.Host

	// 如果无法从请求获取Host，尝试从ServerAddress获取
	serverAddress := system_setting.GetServerAddress()
	if host == "" && serverAddress != "" {
		if parsed, err := url.Parse(serverAddress); err == nil && parsed.Host != "" {
			host = parsed.Host
			if scheme == "" && parsed.Scheme != "" {
				scheme = parsed.Scheme
			}
		}
	}
	if host == "" {
		return nil, common.NewMessage("Cannot determine the Passkey origin. Specify it in the system settings or Passkey settings. Current host: '{{host}}', ServerAddress: '{{address}}'", map[string]any{"host": r.Host, "address": serverAddress})
	}
	if scheme == "" {
		scheme = "https"
	}
	origin := fmt.Sprintf("%s://%s", scheme, host)
	return []string{origin}, nil
}

func resolveRPID(r *http.Request, settings *system_setting.PasskeySettings, origins []string) (string, error) {
	if ids := settings.RPIDs(); len(ids) > 0 {
		return selectRPID(ids, hostWithoutPort(r.Host)), nil
	}
	if len(origins) == 0 {
		return "", common.NewMessage("Passkey has no origin configured, so the RP ID cannot be derived")
	}
	parsed, err := url.Parse(origins[0])
	if err != nil {
		return "", common.NewMessage("Cannot parse the Passkey origin: {{error}}", map[string]any{"error": err.Error()})
	}
	return hostWithoutPort(parsed.Host), nil
}

func hostWithoutPort(host string) string {
	host = strings.TrimSpace(host)
	if host == "" {
		return ""
	}
	if strings.Contains(host, ":") {
		if host, _, err := net.SplitHostPort(host); err == nil {
			return host
		}
	}
	return host
}

func detectScheme(r *http.Request) string {
	if r == nil {
		return ""
	}
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		parts := strings.Split(proto, ",")
		return strings.ToLower(strings.TrimSpace(parts[0]))
	}
	if r.TLS != nil {
		return "https"
	}
	if r.URL != nil && r.URL.Scheme != "" {
		return strings.ToLower(r.URL.Scheme)
	}
	if r.Header.Get("X-Forwarded-Protocol") != "" {
		return strings.ToLower(strings.TrimSpace(r.Header.Get("X-Forwarded-Protocol")))
	}
	return "http"
}

// selectRPID returns the allowed RP ID the request host belongs to (the host
// itself or a parent domain), falling back to the primary one.
func selectRPID(allowed []string, host string) string {
	host = strings.ToLower(host)
	for _, id := range allowed {
		id = hostWithoutPort(id)
		if host == id || strings.HasSuffix(host, "."+id) {
			return id
		}
	}
	return hostWithoutPort(allowed[0])
}

// RPID returns the relying party ID a WebAuthn instance was built for.
func RPID(wa *webauthn.WebAuthn) string {
	if wa == nil || wa.Config == nil {
		return ""
	}
	return wa.Config.RPID
}

// CheckCredentialRPID rejects asserting a credential under another domain and
// records the domain on credentials registered before it was tracked.
func CheckCredentialRPID(credential *model.PasskeyCredential, rpID string) error {
	if credential == nil || rpID == "" {
		return nil
	}
	if credential.RPID != nil && *credential.RPID != "" && *credential.RPID != rpID {
		return common.NewMessage("This Passkey is bound to another domain. Use it on its original domain or choose another verification method")
	}
	credential.RPID = &rpID
	return nil
}
