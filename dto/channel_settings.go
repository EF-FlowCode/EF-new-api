package dto

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

type ErrorFilterRule struct {
	// 匹配条件（多条件 AND，同类条件内 OR）
	StatusCodes     []int    `json:"status_codes,omitempty"`
	MessageContains []string `json:"message_contains,omitempty"`
	ErrorCodes      []string `json:"error_codes,omitempty"`

	// 执行动作
	Action string `json:"action"`

	// Action=rewrite：透传上游状态码，改写返回消息
	RewriteMessage string `json:"rewrite_message,omitempty"`

	// Action=replace：完全拦截，自定义状态码和消息
	ReplaceStatusCode int    `json:"replace_status_code,omitempty"`
	ReplaceMessage    string `json:"replace_message,omitempty"`
}

// RiskControlHeaderRule 用于将 new-api 内部的请求级数据（用户名、用户 ID、令牌 ID 等）
// 透传给上游，便于上游基于这些标识做风控/审计/限流。
//
// Source 取值：
//   - "username"     => new-api 内部用户名
//   - "user_id"      => new-api 用户 ID
//   - "user_email"   => 用户邮箱
//   - "user_group"   => 用户所属分组
//   - "using_group"  => 实际使用的分组（可能因 auto 跨组重试而变动）
//   - "token_id"     => 令牌 ID
//   - "request_id"   => 当前请求 ID
//   - "custom"       => 使用 Value 中的内容，支持占位符（详见 risk control 实现）
type RiskControlHeaderRule struct {
	Name   string `json:"name"`
	Source string `json:"source,omitempty"`
	Value  string `json:"value,omitempty"`
}

type ChannelSettings struct {
	NoChargeEmptyFailure   bool                    `json:"no_charge_empty_failure,omitempty"`
	StrictStreamTerminal   bool                    `json:"strict_stream_terminal,omitempty"`
	ForceFormat            bool                    `json:"force_format,omitempty"`
	ThinkingToContent      bool                    `json:"thinking_to_content,omitempty"`
	Proxy                  string                  `json:"proxy"`
	PassThroughBodyEnabled bool                    `json:"pass_through_body_enabled,omitempty"`
	SystemPrompt           string                  `json:"system_prompt,omitempty"`
	SystemPromptOverride   bool                    `json:"system_prompt_override,omitempty"`
	ErrorFilterRules       []ErrorFilterRule       `json:"error_filter_rules,omitempty"`
	RiskControlHeaders     []RiskControlHeaderRule `json:"risk_control_headers,omitempty"`
	RateLimit              *ChannelRateLimit       `json:"rate_limit,omitempty"`
	HTTPProtocol           string                  `json:"http_protocol,omitempty"`
	HTTP2ConnectionShards  int                     `json:"http2_connection_shards,omitempty"`
	// eflow: 任务插件成片下载。ContentHost 把插件给出的下载地址换成该源（保留路径与签名），
	// 如 "https://203.0.113.30:8443"；ContentConnections 是成片缓存下载的连接数（0 = 默认 8，1 = 单连接顺序下载）。
	ContentHost        string `json:"content_host,omitempty"`
	ContentConnections int    `json:"content_connections,omitempty"`
}

const MaxContentConnections = 16

// ValidateContentDownload (eflow) 只接受 http(s)://host[:port] 形式的源，不带路径、查询与凭据。
func (s *ChannelSettings) ValidateContentDownload() error {
	if s == nil {
		return nil
	}
	if s.ContentConnections < 0 || s.ContentConnections > MaxContentConnections {
		return fmt.Errorf("invalid content_connections: %d", s.ContentConnections)
	}
	if strings.TrimSpace(s.ContentHost) == "" {
		return nil
	}
	u, err := url.Parse(strings.TrimSpace(s.ContentHost))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("invalid content_host: must be http(s)://host[:port]")
	}
	return nil
}

// ContentURL (eflow) 把下载地址的协议与主机换成 ContentHost；未配置或地址无法解析时原样返回。
func (s *ChannelSettings) ContentURL(raw string) string {
	if s == nil || strings.TrimSpace(s.ContentHost) == "" {
		return raw
	}
	target, err := url.Parse(strings.TrimSpace(s.ContentHost))
	if err != nil || target.Host == "" {
		return raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	u.Scheme, u.Host, u.User = target.Scheme, target.Host, nil
	return u.String()
}

const (
	HTTPProtocolAuto         = "auto"
	HTTPProtocolHTTP1        = "http1"
	MaxHTTP2ConnectionShards = 8
)

func (s *ChannelSettings) ValidateHTTPTransport() error {
	if s == nil {
		return nil
	}
	protocol := strings.ToLower(strings.TrimSpace(s.HTTPProtocol))
	switch protocol {
	case "", HTTPProtocolAuto, HTTPProtocolHTTP1:
	default:
		return fmt.Errorf("invalid http_protocol: %s", s.HTTPProtocol)
	}
	if s.HTTP2ConnectionShards < 0 || s.HTTP2ConnectionShards > MaxHTTP2ConnectionShards {
		return fmt.Errorf("invalid http2_connection_shards: %d", s.HTTP2ConnectionShards)
	}
	if protocol == HTTPProtocolHTTP1 && s.HTTP2ConnectionShards > 1 {
		return fmt.Errorf("http2_connection_shards must be 1 when http_protocol is http1")
	}
	return nil
}

// ChannelRateLimit 渠道级 RPM / 并发限流配置
//
// OnLimit 取值：
//   - "skip"   => 满载后跳过该渠道，由 retry 路由到同分组其他渠道（默认）
//   - "queue"  => 满载后串行排队等待，超 QueueMaxWaitMs 或队列深度 QueueDepth 后回退为 skip
//   - "reject" => 满载后直接返回 429，不再 retry 其他渠道
type ChannelRateLimit struct {
	Enabled        bool   `json:"enabled,omitempty"`
	RPM            int    `json:"rpm,omitempty"`         // 每分钟最大请求数，0 = 不限
	Concurrency    int    `json:"concurrency,omitempty"` // 同时在飞请求数上限，0 = 不限
	OnLimit        string `json:"on_limit,omitempty"`
	QueueMaxWaitMs int    `json:"queue_max_wait_ms,omitempty"`
	QueueDepth     int    `json:"queue_depth,omitempty"`
}

type VertexKeyType string

const (
	VertexKeyTypeJSON   VertexKeyType = "json"
	VertexKeyTypeAPIKey VertexKeyType = "api_key"
)

type AwsKeyType string

const (
	AwsKeyTypeAKSK   AwsKeyType = "ak_sk" // 默认
	AwsKeyTypeApiKey AwsKeyType = "api_key"
)

// AwsApiType selects the Bedrock interface. Empty keeps InvokeModel.
type AwsApiType string

const (
	AwsApiTypeInvokeModel AwsApiType = "invoke_model"
	AwsApiTypeMantle      AwsApiType = "mantle"
)

type ChannelOtherSettings struct {
	// eflow: retired routing keys (unified channel routing, phase 8). Before
	// channel_routing they decided the routing of OpenAI / Anthropic channels
	// (upstream_protocols, rejected_protocols and their confirmation) and of
	// Custom channels (advanced_custom). This binary never reads them; they are
	// kept as opaque JSON so that a value of any shape neither fails parsing
	// (GetOtherSettings would reset the whole settings object) nor disappears
	// when settings are written back through this struct.
	RetiredUpstreamProtocols              json.RawMessage              `json:"upstream_protocols,omitempty"`
	RetiredRejectedProtocols              json.RawMessage              `json:"rejected_protocols,omitempty"`
	RetiredUpstreamProtocolsConfirmedAt   json.RawMessage              `json:"upstream_protocols_confirmed_at,omitempty"`
	RetiredUpstreamProtocolsConfirmedBy   json.RawMessage              `json:"upstream_protocols_confirmed_by,omitempty"`
	RetiredAdvancedCustom                 json.RawMessage              `json:"advanced_custom,omitempty"`
	UpstreamProtocolProbe                 *UpstreamProtocolProbeResult `json:"upstream_protocol_probe,omitempty"`
	AzureResponsesVersion                 string                       `json:"azure_responses_version,omitempty"`
	VertexKeyType                         VertexKeyType                `json:"vertex_key_type,omitempty"`    // "json" or "api_key"
	VertexProjectID                       string                       `json:"vertex_project_id,omitempty"`  // 仅 vertex_key_type=api_key 时使用；JSON 模式从 service account 解析
	VertexAPIVersion                      string                       `json:"vertex_api_version,omitempty"` // Google 模型（Gemini、Imagen）请求路径版本："v1"（默认）或 "v1beta1"
	OpenRouterEnterprise                  *bool                        `json:"openrouter_enterprise,omitempty"`
	ClaudeBetaQuery                       bool                         `json:"claude_beta_query,omitempty"`         // Claude 渠道是否强制追加 ?beta=true
	OllamaOpenAIChat                      bool                         `json:"ollama_openai_chat,omitempty"`        // Ollama 对话补全改走 OpenAI 兼容的 /v1/chat/completions（默认原生 /api/chat）
	AllowServiceTier                      bool                         `json:"allow_service_tier,omitempty"`        // 是否允许 service_tier 透传（默认过滤以避免额外计费）
	AllowInferenceGeo                     bool                         `json:"allow_inference_geo,omitempty"`       // 是否允许 inference_geo 透传（仅 Claude，默认过滤以满足数据驻留合规
	AllowSpeed                            bool                         `json:"allow_speed,omitempty"`               // 是否允许 speed 透传（仅 Claude，默认过滤以避免意外切换推理速度模式）
	AllowSafetyIdentifier                 bool                         `json:"allow_safety_identifier,omitempty"`   // 是否允许 safety_identifier 透传（默认过滤以保护用户隐私）
	DisableStore                          bool                         `json:"disable_store,omitempty"`             // 是否禁用 store 透传（默认允许透传，禁用后可能导致 Codex 无法使用）
	AllowIncludeObfuscation               bool                         `json:"allow_include_obfuscation,omitempty"` // 是否允许 stream_options.include_obfuscation 透传（默认过滤以避免关闭流混淆保护）
	AwsKeyType                            AwsKeyType                   `json:"aws_key_type,omitempty"`
	AwsApiType                            AwsApiType                   `json:"aws_api_type,omitempty"`                               // invoke_model（默认）或 mantle
	UpstreamModelUpdateCheckEnabled       bool                         `json:"upstream_model_update_check_enabled,omitempty"`        // 是否检测上游模型更新
	UpstreamModelUpdateAutoSyncEnabled    bool                         `json:"upstream_model_update_auto_sync_enabled,omitempty"`    // 是否自动同步上游模型更新
	UpstreamModelUpdateLastCheckTime      int64                        `json:"upstream_model_update_last_check_time,omitempty"`      // 上次检测时间
	UpstreamModelUpdateLastDetectedModels []string                     `json:"upstream_model_update_last_detected_models,omitempty"` // 上次检测到的可加入模型
	UpstreamModelUpdateLastRemovedModels  []string                     `json:"upstream_model_update_last_removed_models,omitempty"`  // 上次检测到的可删除模型
	UpstreamModelUpdateIgnoredModels      []string                     `json:"upstream_model_update_ignored_models,omitempty"`       // 手动忽略的模型
	RatioSyncAccessToken                  string                       `json:"ratio_sync_access_token,omitempty"`                    // 上游价格接口访问令牌
	RatioSyncUserID                       int                          `json:"ratio_sync_user_id,omitempty"`                         // 上游 New-Api-User
	// AdvancedCustom is runtime only and never stored: the proxy routes the
	// Advanced Custom adaptor relays through for one attempt (set from the
	// routing table), and the fixed vLLM / SGLang preset that
	// model.Channel.GetOtherSettings applies.
	AdvancedCustom *AdvancedCustomConfig `json:"-"`
	// ChannelRouting is the unified routing table (written by the channel
	// editor). Without it a channel follows its type defaults
	// (DefaultChannelRouting). A value this binary cannot parse is kept as is
	// and ignored.
	ChannelRouting *ChannelRouting `json:"channel_routing,omitempty"`
}

func (s *ChannelOtherSettings) IsOpenRouterEnterprise() bool {
	if s == nil || s.OpenRouterEnterprise == nil {
		return false
	}
	return *s.OpenRouterEnterprise
}
