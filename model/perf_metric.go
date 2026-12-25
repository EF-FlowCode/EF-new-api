package model

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// PerfMetric stores aggregated relay performance metrics for the model square.
type PerfMetric struct {
	OutcomeCount     int64  `json:"-" gorm:"default:0"`
	CompleteCount    int64  `json:"-" gorm:"default:0"`
	InterruptedCount int64  `json:"-" gorm:"default:0"`
	CancelledCount   int64  `json:"-" gorm:"default:0"`
	Id               int    `json:"id" gorm:"primaryKey"`
	ModelName        string `json:"model_name" gorm:"size:128;uniqueIndex:idx_perf_model_group_bucket,priority:1"`
	Group            string `json:"group" gorm:"column:group;size:64;uniqueIndex:idx_perf_model_group_bucket,priority:2"`
	BucketTs         int64  `json:"bucket_ts" gorm:"uniqueIndex:idx_perf_model_group_bucket,priority:3;index:idx_perf_bucket_ts"`
	RequestCount     int64  `json:"-" gorm:"default:0"`
	SuccessCount     int64  `json:"-" gorm:"default:0"`
	TotalLatencyMs   int64  `json:"-" gorm:"default:0"`
	TtftSumMs        int64  `json:"-" gorm:"default:0"`
	TtftCount        int64  `json:"-" gorm:"default:0"`
	OutputTokens     int64  `json:"-" gorm:"default:0"`
	GenerationMs     int64  `json:"-" gorm:"default:0"`
}

func (PerfMetric) TableName() string {
	return "perf_metrics"
}

func UpsertPerfMetric(metric *PerfMetric) error {
	if metric == nil || (metric.RequestCount == 0 && metric.OutcomeCount == 0) {
		return nil
	}
	return DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "model_name"},
			{Name: "group"},
			{Name: "bucket_ts"},
		},
		DoUpdates: clause.Assignments(map[string]any{
			"outcome_count":     gorm.Expr("perf_metrics.outcome_count + ?", metric.OutcomeCount),
			"complete_count":    gorm.Expr("perf_metrics.complete_count + ?", metric.CompleteCount),
			"interrupted_count": gorm.Expr("perf_metrics.interrupted_count + ?", metric.InterruptedCount),
			"cancelled_count":   gorm.Expr("perf_metrics.cancelled_count + ?", metric.CancelledCount),
			"request_count":     gorm.Expr("perf_metrics.request_count + ?", metric.RequestCount),
			"success_count":     gorm.Expr("perf_metrics.success_count + ?", metric.SuccessCount),
			"total_latency_ms":  gorm.Expr("perf_metrics.total_latency_ms + ?", metric.TotalLatencyMs),
			"ttft_sum_ms":       gorm.Expr("perf_metrics.ttft_sum_ms + ?", metric.TtftSumMs),
			"ttft_count":        gorm.Expr("perf_metrics.ttft_count + ?", metric.TtftCount),
			"output_tokens":     gorm.Expr("perf_metrics.output_tokens + ?", metric.OutputTokens),
			"generation_ms":     gorm.Expr("perf_metrics.generation_ms + ?", metric.GenerationMs),
		}),
	}).Create(metric).Error
}

func GetPerfMetrics(modelName string, group string, startTs int64, endTs int64) ([]PerfMetric, error) {
	var metrics []PerfMetric
	query := DB.Model(&PerfMetric{}).
		Where("model_name = ? AND bucket_ts >= ? AND bucket_ts <= ?", modelName, startTs, endTs)
	if group != "" {
		query = query.Where(commonGroupCol+" = ?", group)
	}
	err := query.Order("bucket_ts ASC").Find(&metrics).Error
	return metrics, err
}

type PerfMetricSummary struct {
	OutcomeCount     int64  `json:"-" gorm:"default:0"`
	CompleteCount    int64  `json:"-" gorm:"default:0"`
	InterruptedCount int64  `json:"-" gorm:"default:0"`
	CancelledCount   int64  `json:"-" gorm:"default:0"`
	ModelName        string `json:"model_name"`
	RequestCount     int64  `json:"request_count"`
	SuccessCount     int64  `json:"success_count"`
	TotalLatencyMs   int64  `json:"total_latency_ms"`
	OutputTokens     int64  `json:"output_tokens"`
	GenerationMs     int64  `json:"generation_ms"`
}

func GetPerfMetricsSummaryAll(startTs int64, endTs int64, groups []string) ([]PerfMetricSummary, error) {
	var summaries []PerfMetricSummary
	query := DB.Model(&PerfMetric{}).
		Select("model_name, SUM(request_count) as request_count, SUM(success_count) as success_count, SUM(outcome_count) as outcome_count, SUM(complete_count) as complete_count, SUM(interrupted_count) as interrupted_count, SUM(cancelled_count) as cancelled_count, SUM(total_latency_ms) as total_latency_ms, SUM(output_tokens) as output_tokens, SUM(generation_ms) as generation_ms").
		Where("bucket_ts >= ? AND bucket_ts <= ?", startTs, endTs)
	if groups != nil {
		if len(groups) == 0 {
			return summaries, nil
		}
		query = query.Where(commonGroupCol+" IN ?", groups)
	}
	err := query.
		Group("model_name").
		Having("SUM(request_count) > 0 OR SUM(outcome_count) > 0").
		Find(&summaries).Error
	return summaries, err
}

// PerfMetricBucket is a per (model, bucket) latency rollup used to draw the
// leaderboard latency sparkline. Only latency totals are selected — no token
// volume — so it carries nothing that could reverse-engineer platform usage.
type PerfMetricBucket struct {
	ModelName      string `json:"model_name"`
	BucketTs       int64  `json:"bucket_ts"`
	RequestCount   int64  `json:"request_count"`
	TotalLatencyMs int64  `json:"total_latency_ms"`
}

func GetPerfMetricsBucketedAll(startTs int64, endTs int64, groups []string) ([]PerfMetricBucket, error) {
	var rows []PerfMetricBucket
	query := DB.Model(&PerfMetric{}).
		Select("model_name, bucket_ts, SUM(request_count) as request_count, SUM(total_latency_ms) as total_latency_ms").
		Where("bucket_ts >= ? AND bucket_ts <= ?", startTs, endTs)
	if groups != nil {
		if len(groups) == 0 {
			return rows, nil
		}
		query = query.Where(commonGroupCol+" IN ?", groups)
	}
	err := query.
		Group("model_name, bucket_ts").
		Having("SUM(request_count) > 0").
		Order("bucket_ts ASC").
		Find(&rows).Error
	return rows, err
}

func DeletePerfMetricsBefore(cutoffTs int64) error {
	if cutoffTs <= 0 {
		return nil
	}
	return DB.Where("bucket_ts < ?", cutoffTs).Delete(&PerfMetric{}).Error
}
