package perfmetrics

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestStreamOutcomeRates(t *testing.T) {
	var b atomicBucket
	for _, s := range []Sample{
		{Success: true}, {Success: true, Interrupted: true}, {Success: true, Cancelled: true}, {Cancelled: true, CancelOnly: true}, {Success: false},
	} {
		b.add(s)
	}
	got := b.drain()
	require.Equal(t, int64(4), got.requestCount)
	require.Equal(t, int64(3), got.successCount)
	require.Equal(t, 75.0, successRate(got))
	require.Equal(t, 33.33, *rates(got).CompleteRate)
	require.Equal(t, 33.33, *rates(got).InterruptionRate)
	require.Equal(t, 40.0, *rates(got).ClientCancelRate)
	b.addCounters(got)
	require.Equal(t, got, b.snapshot())
	legacy := counters{requestCount: 4, successCount: 4}
	require.Nil(t, rates(legacy).CompleteRate)
	require.Nil(t, rates(legacy).InterruptionRate)
	require.Nil(t, rates(legacy).ClientCancelRate)
	m := map[bucketKey]counters{}
	k := bucketKey{model: "m", group: "a", bucketTs: 1234}
	mergeCounters(m, k, legacy)
	mergeCounters(m, k, got)
	row := buildQueryResult("m", m).Groups[0]
	require.Equal(t, 87.5, row.SuccessRate)
	require.Equal(t, 33.33, *row.CompleteRate)
	require.Equal(t, 40.0, *row.Series[0].ClientCancelRate)
	only := rates(counters{outcomeCount: 1, cancelledCount: 1})
	require.Nil(t, only.CompleteRate)
	require.Equal(t, 100.0, *only.ClientCancelRate)
}
