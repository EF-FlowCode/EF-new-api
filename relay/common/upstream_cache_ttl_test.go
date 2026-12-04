package common

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestJSONRequestsCacheTTL1h(t *testing.T) {
	cases := []struct {
		name string
		body string
		want bool
	}{
		{"no cache control", `{"model":"claude","messages":[{"role":"user","content":"hi"}]}`, false},
		{"default 5m cache", `{"system":[{"type":"text","text":"s","cache_control":{"type":"ephemeral"}}]}`, false},
		{"explicit 5m", `{"system":[{"type":"text","text":"s","cache_control":{"type":"ephemeral","ttl":"5m"}}]}`, false},
		{"1h", `{"system":[{"type":"text","text":"s","cache_control":{"type":"ephemeral","ttl":"1h"}}]}`, true},
		{"1h with spaces", "{\"cache_control\" : { \"type\" : \"ephemeral\" , \"ttl\" :\n \"1h\" }}", true},
		{"5m then 1h", `{"a":{"ttl":"5m"},"b":{"ttl":"1h"}}`, true},
		{"mention inside text", `{"content":"set \"ttl\":\"1h\" in cache_control"}`, false},
		{"ttl as a value", `{"name":"ttl","value":"1h"}`, false},
		{"truncated after key", `{"ttl"`, false},
		{"truncated after colon", `{"ttl":`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := jsonRequestsCacheTTL1h(strings.NewReader(tc.body))
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}

// The key can straddle the scanner's buffer; a long base64 field without
// quotes forces ReadSlice past its buffer size first.
func TestJSONRequestsCacheTTL1hAcrossBufferBoundary(t *testing.T) {
	for _, pad := range []int{32<<10 - 3, 32<<10 - 1, 32 << 10, 100 << 10} {
		body := `{"data":"` + strings.Repeat("A", pad) + `","cache_control":{"ttl":"1h"}}`
		got, err := jsonRequestsCacheTTL1h(strings.NewReader(body))
		require.NoError(t, err)
		require.True(t, got, "pad %d", pad)
	}
}

func TestScanUpstreamCacheTTL(t *testing.T) {
	body1h := []byte(`{"system":[{"cache_control":{"type":"ephemeral","ttl":"1h"}}]}`)
	replayable, closer, err := NewOutboundJSONBody(body1h)
	require.NoError(t, err)
	defer closer.Close()
	require.Equal(t, UpstreamCacheTTLHas1h, ScanUpstreamCacheTTL(replayable))
	// Scanning uses an independent reader; the body sent upstream is intact.
	sent, err := io.ReadAll(replayable)
	require.NoError(t, err)
	require.Equal(t, body1h, sent)

	body5m := []byte(`{"system":[{"cache_control":{"type":"ephemeral"}}]}`)
	replayable5m, closer5m, err := NewOutboundJSONBody(body5m)
	require.NoError(t, err)
	defer closer5m.Close()
	require.Equal(t, UpstreamCacheTTLNo1h, ScanUpstreamCacheTTL(replayable5m))

	// A plain reader cannot be scanned without consuming it.
	require.Equal(t, UpstreamCacheTTLUnknown, ScanUpstreamCacheTTL(bytes.NewReader(body5m)))
	require.Equal(t, UpstreamCacheTTLUnknown, ScanUpstreamCacheTTL(nil))
}
