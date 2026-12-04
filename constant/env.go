package constant

var StreamingTimeout int
var DifyDebug bool
var MaxFileDownloadMB int
var StreamScannerMaxBufferMB int

// UpstreamUsageGraceSeconds keeps an upstream call alive this long after the
// client disconnected, so a response that is about to finish still reports its
// real usage for billing. <= 0 cancels the upstream call with the client.
var UpstreamUsageGraceSeconds int

// DownloadTimeoutSeconds bounds one URL download (service.DoDownloadRequest)
// from sending the request to reading the last byte of the body. <= 0 disables
// the bound.
var DownloadTimeoutSeconds = 60

// PreConsumeDefaultOutputTokens is the output token count pre-consume assumes
// for a token-billed text generation request that sets no max_tokens, so that
// concurrent requests are bounded by the balance. <= 0 assumes no output.
var PreConsumeDefaultOutputTokens int
var ForceStreamOption bool
var CountToken bool
var GetMediaToken bool
var GetMediaTokenNotStream bool
var UpdateTask bool
var MaxRequestBodyMB int

// AnonymousRequestBodyLimitKB limits request bodies on unauthenticated API
// endpoints. A value of 0 disables the route-level limit.
var AnonymousRequestBodyLimitKB int
var AzureDefaultAPIVersion string
var NotifyLimitCount int
var NotificationLimitDurationMinute int
var GenerateDefaultToken bool
var ErrorLogEnabled bool
var TaskQueryLimit int
var TaskTimeoutMinutes int

// TaskPollMaxFailures 异步任务连续轮询失败阈值，达到后任务失败并退款；<= 0 关闭。
var TaskPollMaxFailures = 120

// temporary variable for sora patch, will be removed in future
var TaskPricePatches []string

// TrustedRedirectDomains is a list of trusted domains for redirect URL validation.
// Domains support subdomain matching (e.g., "example.com" matches "sub.example.com").
var TrustedRedirectDomains []string
