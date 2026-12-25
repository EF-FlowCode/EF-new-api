package service

import (
	"testing"

	"eflow.local/new-api/internal/drainpool"
	"github.com/stretchr/testify/require"
)

// The hourly cleanup is a resident loop. Counting it as drain work would keep
// every process at pending>=1 forever: the old blue/green slot could never
// finish draining and the worker handoff would time out.
func TestStartLogExportFileCleanupIsNotDrainWork(t *testing.T) {
	t.Setenv("LOG_EXPORT_DIR", t.TempDir())
	before := drainpool.Pending()

	StartLogExportFileCleanup()

	require.LessOrEqual(t, drainpool.Pending(), before)
}
