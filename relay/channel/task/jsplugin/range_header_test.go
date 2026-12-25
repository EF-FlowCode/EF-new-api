package jsplugin

import "testing"

// eflow: credentialless 内容只放行单个 bytes 范围头，其它头（含凭据）一律拒绝。
func TestOnlyByteRangeHeader(t *testing.T) {
	cases := []struct {
		headers map[string]string
		ok      bool
	}{
		{nil, true},
		{map[string]string{}, true},
		{map[string]string{"Range": "bytes=0-1048575"}, true},
		{map[string]string{"range": "bytes=1048576-"}, true},
		{map[string]string{"Authorization": "Bearer x"}, false},
		{map[string]string{"Range": "bytes=0-1", "Authorization": "Bearer x"}, false},
		{map[string]string{"Range": "items=0-1"}, false},
		{map[string]string{"Range": "bytes=-500"}, false},
		{map[string]string{"Range": "bytes=0-1, 5-9"}, false},
		{map[string]string{"Range": "bytes=0-1\r\nX-Evil: 1"}, false},
	}
	for _, c := range cases {
		if got := onlyByteRangeHeader(c.headers); got != c.ok {
			t.Errorf("onlyByteRangeHeader(%v) = %v, want %v", c.headers, got, c.ok)
		}
	}
}
