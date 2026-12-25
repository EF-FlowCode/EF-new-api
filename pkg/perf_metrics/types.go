package perfmetrics

import "sync"

type Store interface {
	Record(sample Sample)
	Query(params QueryParams) (QueryResult, error)
}

type outcomeRates struct {
	CompleteRate     *float64 `json:"complete_rate"`
	InterruptionRate *float64 `json:"interruption_rate"`
	ClientCancelRate *float64 `json:"client_cancel_rate"`
}

type Sample struct {
	Interrupted  bool
	Cancelled    bool
	Failed       bool
	CancelOnly   bool
	Model        string
	Group        string
	LatencyMs    int64
	TtftMs       int64
	HasTtft      bool
	Success      bool
	OutputTokens int64
	GenerationMs int64
}

type QueryParams struct {
	Model string
	Group string
	Hours int
}

type BucketPoint struct {
	outcomeRates
	Ts           int64   `json:"ts"`
	AvgTtftMs    int64   `json:"avg_ttft_ms"`
	AvgLatencyMs int64   `json:"avg_latency_ms"`
	SuccessRate  float64 `json:"success_rate"`
	AvgTps       float64 `json:"avg_tps"`
}

type GroupResult struct {
	outcomeRates
	Group        string        `json:"group"`
	AvgTtftMs    int64         `json:"avg_ttft_ms"`
	AvgLatencyMs int64         `json:"avg_latency_ms"`
	SuccessRate  float64       `json:"success_rate"`
	AvgTps       float64       `json:"avg_tps"`
	Series       []BucketPoint `json:"series"`
}

type QueryResult struct {
	ModelName    string        `json:"model_name"`
	SeriesSchema string        `json:"series_schema"`
	Groups       []GroupResult `json:"groups"`
}

type ModelSummary struct {
	outcomeRates
	ModelName    string  `json:"model_name"`
	AvgLatencyMs int64   `json:"avg_latency_ms"`
	SuccessRate  float64 `json:"success_rate"`
	AvgTps       float64 `json:"avg_tps"`
	// LatencySeries is per-bucket avg latency (ms) over the window, oldest first,
	// for the leaderboard sparkline. Only averaged latency — never request volume.
	LatencySeries []int64 `json:"latency_series,omitempty"`
	RequestCount  int64   `json:"-"`
}

type SummaryAllResult struct {
	Models []ModelSummary `json:"models"`
}

type bucketKey struct {
	model    string
	group    string
	bucketTs int64
}

type counters struct {
	outcomeCount     int64
	completeCount    int64
	interruptedCount int64
	cancelledCount   int64
	requestCount     int64
	successCount     int64
	totalLatencyMs   int64
	ttftSumMs        int64
	ttftCount        int64
	outputTokens     int64
	generationMs     int64
}

// 同一条请求的分母与分类必须一并读取、落库和恢复。
type atomicBucket struct {
	mu    sync.Mutex
	value counters
}

func (b *atomicBucket) add(sample Sample) {
	b.mu.Lock()
	defer b.mu.Unlock()
	c := &b.value
	c.outcomeCount++
	switch {
	case sample.Cancelled:
		c.cancelledCount++
	case sample.Interrupted:
		c.interruptedCount++
	case sample.Success && !sample.Failed:
		c.completeCount++
	}
	if sample.CancelOnly {
		return
	}
	c.requestCount++
	if sample.Success {
		c.successCount++
	}
	if sample.LatencyMs > 0 {
		c.totalLatencyMs += sample.LatencyMs
	}
	if sample.HasTtft && sample.TtftMs >= 0 {
		c.ttftCount++
		c.ttftSumMs += sample.TtftMs
	}
	if sample.OutputTokens > 0 && sample.GenerationMs > 0 {
		c.outputTokens += sample.OutputTokens
		c.generationMs += sample.GenerationMs
	}
}
func (b *atomicBucket) snapshot() counters {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.value
}

func (b *atomicBucket) drain() counters {
	b.mu.Lock()
	defer b.mu.Unlock()
	v := b.value
	b.value = counters{}
	return v
}

func (b *atomicBucket) addCounters(c counters) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.value.merge(c)
}

func (c *counters) merge(v counters) {
	c.requestCount += v.requestCount
	c.successCount += v.successCount
	c.outcomeCount += v.outcomeCount
	c.completeCount += v.completeCount
	c.interruptedCount += v.interruptedCount
	c.cancelledCount += v.cancelledCount
	c.totalLatencyMs += v.totalLatencyMs
	c.ttftSumMs += v.ttftSumMs
	c.ttftCount += v.ttftCount
	c.outputTokens += v.outputTokens
	c.generationMs += v.generationMs
}
