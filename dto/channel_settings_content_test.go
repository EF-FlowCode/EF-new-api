package dto

import "testing"

// eflow: 成片下载源 content_host 只接受 http(s)://host[:port]；替换时保留路径与签名参数。
func TestChannelSettingsContentDownload(t *testing.T) {
	valid := []ChannelSettings{
		{},
		{ContentHost: "https://203.0.113.30:8443"},
		{ContentHost: "https://203.0.113.30:8443/", ContentConnections: 1},
		{ContentHost: "http://cdn.example.com", ContentConnections: MaxContentConnections},
	}
	for _, s := range valid {
		if err := s.ValidateContentDownload(); err != nil {
			t.Errorf("%+v should be valid: %v", s, err)
		}
	}
	invalid := []ChannelSettings{
		{ContentHost: "203.0.113.30:8443"},
		{ContentHost: "ftp://203.0.113.30"},
		{ContentHost: "https://user:pass@203.0.113.30:8443"},
		{ContentHost: "https://203.0.113.30:8443/v1"},
		{ContentHost: "https://203.0.113.30:8443/?a=1"},
		{ContentConnections: -1},
		{ContentConnections: MaxContentConnections + 1},
	}
	for _, s := range invalid {
		if err := s.ValidateContentDownload(); err == nil {
			t.Errorf("%+v should be rejected", s)
		}
	}

	s := ChannelSettings{ContentHost: "https://203.0.113.30:8443"}
	got := s.ContentURL("https://www.supplier.example/v1/seedance/download/video_x?expires=1&token=abc%2Bd")
	want := "https://203.0.113.30:8443/v1/seedance/download/video_x?expires=1&token=abc%2Bd"
	if got != want {
		t.Errorf("ContentURL = %q, want %q", got, want)
	}
	if raw := "https://a.example/x?y=1"; (&ChannelSettings{}).ContentURL(raw) != raw {
		t.Error("ContentURL without content_host must keep the URL")
	}
}
