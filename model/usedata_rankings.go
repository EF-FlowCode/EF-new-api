package model

import (
	"fmt"

	"gorm.io/gorm"
)

type RankingQuotaBucket struct {
	ModelName string `json:"model_name"`
	Bucket    int64  `json:"bucket"`
	Tokens    int64  `json:"tokens"`
}

// ModelSquareGroupUsage keeps the permission boundary until each request has
// matched its actual set of enabled (model, group) pairs. quota_data has no group.
type ModelSquareGroupUsage struct {
	ModelName string
	Group     string
	Requests  int64
	Tokens    int64
}

func ModelSquareUsageByGroup(start, end int64) ([]ModelSquareGroupUsage, error) {
	var rows []ModelSquareGroupUsage
	err := DB.Model(&PerfMetric{}).
		Select("model_name, "+commonGroupCol+", SUM(request_count) AS requests, SUM(output_tokens) AS tokens").
		Where("bucket_ts BETWEEN ? AND ? AND model_name <> '' AND request_count > 0", start, end).
		Group("model_name, " + commonGroupCol).Scan(&rows).Error
	return rows, err
}

type ModelUsageTotal struct {
	ModelName string `json:"model_name"`
	Requests  int64  `json:"requests"`
	Tokens    int64  `json:"tokens"`
}

// GetModelUsageTotals sums requests and tokens per model, including models
// that used no tokens（按上游 c27abf362）。只读按小时汇总的 quota_data，按
// created_at 区间走 idx_qdt_created_at，不碰 logs 大表。
func GetModelUsageTotals(startTime int64, endTime int64) ([]ModelUsageTotal, error) {
	var rows []ModelUsageTotal
	query := DB.Table("quota_data").
		Select("model_name, sum(count) as requests, sum(token_used) as tokens").
		Where("model_name <> ''").
		Group("model_name")
	query = applyRankingQuotaTimeRange(query, startTime, endTime)
	err := query.Find(&rows).Error
	return rows, err
}

func GetRankingQuotaBuckets(startTime int64, endTime int64, bucketSize int64) ([]RankingQuotaBucket, error) {
	if bucketSize <= 0 {
		bucketSize = 3600
	}
	bucketExpr := rankingBucketExpr(bucketSize)
	var rows []RankingQuotaBucket
	query := DB.Table("quota_data").
		Select(fmt.Sprintf("model_name, %s as bucket, sum(token_used) as tokens", bucketExpr)).
		Where("model_name <> ''").
		Group(fmt.Sprintf("model_name, %s", bucketExpr)).
		Having("sum(token_used) > 0").
		Order("bucket ASC")
	query = applyRankingQuotaTimeRange(query, startTime, endTime)
	err := query.Find(&rows).Error
	return rows, err
}

func rankingBucketExpr(bucketSize int64) string {
	return fmt.Sprintf("FLOOR(created_at / %d) * %d", bucketSize, bucketSize)
}

func applyRankingQuotaTimeRange(query *gorm.DB, startTime int64, endTime int64) *gorm.DB {
	if startTime > 0 {
		query = query.Where("created_at >= ?", startTime)
	}
	if endTime > 0 {
		query = query.Where("created_at <= ?", endTime)
	}
	return query
}
