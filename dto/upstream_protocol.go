package dto

// eflow: protocol routing probe results.

const (
	UpstreamProtocolVerdictSupported   = "supported"
	UpstreamProtocolVerdictUnsupported = "unsupported"
	UpstreamProtocolVerdictUnknown     = "unknown"
)

// UpstreamProtocolProbeAttempt is one probe request against the upstream.
type UpstreamProtocolProbeAttempt struct {
	Stream           bool  `json:"stream"`
	StatusCode       int   `json:"status_code"`
	DurationMs       int64 `json:"duration_ms"`
	OK               bool  `json:"ok"`
	ClientRestricted bool  `json:"client_restricted,omitempty"`
	// AnswerOK reports whether the reply solved the random question. A wrong
	// answer with a valid structure suggests a canned upstream reply.
	AnswerOK bool   `json:"answer_ok"`
	Error    string `json:"error,omitempty"`
}

// UpstreamProtocolProbeItem is the verdict for one protocol.
type UpstreamProtocolProbeItem struct {
	Protocol string                         `json:"protocol"`
	Verdict  string                         `json:"verdict"`
	Reason   string                         `json:"reason,omitempty"`
	Attempts []UpstreamProtocolProbeAttempt `json:"attempts,omitempty"`
	// TrafficCount is the number of native successful requests on this
	// channel in the evidence window. It is reference information only.
	TrafficCount int64 `json:"traffic_count"`
}

// UpstreamProtocolProbeResult is the last probe of a channel. It is shown to
// the administrator (the routing editor recommends a preset from it) and never
// changes routing by itself.
type UpstreamProtocolProbeResult struct {
	ProbedAt int64                       `json:"probed_at"`
	Model    string                      `json:"model"`
	Items    []UpstreamProtocolProbeItem `json:"items"`
}
