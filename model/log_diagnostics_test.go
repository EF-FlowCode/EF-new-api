package model

import (
	"eflow.local/new-api/common"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestPublicErrorLogDiagnostics(t *testing.T) {
	original := Log{Type: LogTypeError, Content: "Bearer secret", Other: `{"admin_info":{"channel_id":904},"stream_status":{"errors":["dial tcp secret:443"],"end_error":"api_key=secret","status":"error"},"upstream_error_type":"overloaded_error"}`}
	for _, mode := range []string{"write", "admin", "user", "root"} {
		l := original
		switch mode {
		case "write":
			require.NoError(t, l.BeforeCreate(nil))
		case "admin":
			FormatAdminLogs([]*Log{&l}, common.RoleAdminUser)
		case "root":
			FormatAdminLogs([]*Log{&l}, common.RoleRootUser)
		case "user":
			formatUserLogs([]*Log{&l}, 0)
		}
		require.NotContains(t, l.Content+l.Other, "secret")
		if mode == "user" {
			require.NotContains(t, l.Other, "end_error")
			require.NotContains(t, l.Other, "904")
		} else {
			require.Contains(t, l.Other, "904")
			require.Contains(t, l.Other, "overloaded_error")
		}
	}
}
