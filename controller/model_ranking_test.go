package controller

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// useModelRankingBuilder 把排行榜重算换成桩并清空缓存，测试结束后还原。
func useModelRankingBuilder(t *testing.T, builder func(string) (modelRankingPayload, error)) {
	t.Helper()
	modelRankingCacheMu.Lock()
	previousCache := modelRankingCache
	modelRankingCache = map[string]modelRankingCached{}
	modelRankingCacheMu.Unlock()
	previousBuilder := modelRankingBuilder
	modelRankingBuilder = builder
	t.Cleanup(func() {
		modelRankingBuilder = previousBuilder
		modelRankingCacheMu.Lock()
		modelRankingCache = previousCache
		modelRankingCacheMu.Unlock()
	})
}

func seedModelRankingCache(rangeKey string, age time.Duration) {
	modelRankingCacheMu.Lock()
	defer modelRankingCacheMu.Unlock()
	modelRankingCache[rangeKey] = modelRankingCached{
		payload: modelRankingPayload{Range: rangeKey, GeneratedAt: 1},
		at:      time.Now().Add(-age),
	}
}

type modelRankingResponse struct {
	Success bool                `json:"success"`
	Message string              `json:"message"`
	Data    modelRankingPayload `json:"data"`
}

// fetchModelRanking 不做断言，可以在测试的子 goroutine 里调用。
func fetchModelRanking(query string) (modelRankingResponse, error) {
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/model_ranking"+query, nil)
	GetModelRanking(ctx)
	var response modelRankingResponse
	if recorder.Code != http.StatusOK {
		return response, fmt.Errorf("unexpected status %d", recorder.Code)
	}
	err := json.Unmarshal(recorder.Body.Bytes(), &response)
	return response, err
}

func requestModelRanking(t *testing.T, query string) modelRankingResponse {
	t.Helper()
	response, err := fetchModelRanking(query)
	require.NoError(t, err)
	return response
}

// 缓存未命中时，同一区间的并发请求只触发一次重算，所有请求拿到同一份结果。
func TestGetModelRankingCoalescesConcurrentCacheMisses(t *testing.T) {
	var builds atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	useModelRankingBuilder(t, func(rangeKey string) (modelRankingPayload, error) {
		if builds.Add(1) == 1 {
			close(started)
		}
		<-release
		return modelRankingPayload{Range: rangeKey, GeneratedAt: 42}, nil
	})

	const callers = 20
	responses := make([]modelRankingResponse, callers)
	failures := make([]error, callers)
	var entered, finished sync.WaitGroup
	entered.Add(callers)
	finished.Add(callers)
	for i := range callers {
		go func() {
			defer finished.Done()
			entered.Done()
			responses[i], failures[i] = fetchModelRanking("?range=all")
		}()
	}
	entered.Wait()
	<-started
	// 重算卡在 release 上；给其余请求留出时间走到缓存未命中的分支。
	// 没有合并时它们会各自进入重算，builds 就会大于 1。
	time.Sleep(200 * time.Millisecond)
	close(release)
	finished.Wait()

	require.EqualValues(t, 1, builds.Load(), "concurrent cache misses must share one rebuild")
	for i, response := range responses {
		require.NoError(t, failures[i], "caller %d", i)
		require.True(t, response.Success, "caller %d", i)
		require.Equal(t, "all", response.Data.Range, "caller %d", i)
		require.EqualValues(t, 42, response.Data.GeneratedAt, "caller %d", i)
	}

	// 重算结果进了缓存：后续请求不再重算。
	require.True(t, requestModelRanking(t, "?range=all").Success)
	require.EqualValues(t, 1, builds.Load())
}

// 不同区间互不合并，各算各的。
func TestGetModelRankingRebuildsEachRangeSeparately(t *testing.T) {
	var mu sync.Mutex
	built := map[string]int{}
	useModelRankingBuilder(t, func(rangeKey string) (modelRankingPayload, error) {
		mu.Lock()
		defer mu.Unlock()
		built[rangeKey]++
		return modelRankingPayload{Range: rangeKey}, nil
	})

	for _, rangeKey := range []string{"today", "week", "month", "year", "all"} {
		response := requestModelRanking(t, "?range="+rangeKey)
		require.True(t, response.Success)
		require.Equal(t, rangeKey, response.Data.Range)
	}
	// 空值和不认识的区间照旧落到 week，命中上面刚写入的缓存。
	require.Equal(t, "week", requestModelRanking(t, "").Data.Range)
	require.Equal(t, "week", requestModelRanking(t, "?range=decade").Data.Range)

	require.Equal(t, map[string]int{"today": 1, "week": 1, "month": 1, "year": 1, "all": 1}, built)
}

// year / all 缓存 10 分钟，其余区间仍是 60 秒。
func TestModelRankingCacheTTLByRange(t *testing.T) {
	for rangeKey, want := range map[string]time.Duration{
		"today": 60 * time.Second,
		"week":  60 * time.Second,
		"month": 60 * time.Second,
		"year":  10 * time.Minute,
		"all":   10 * time.Minute,
	} {
		require.Equal(t, want, modelRankingCacheTTLFor(rangeKey), rangeKey)
	}

	var builds atomic.Int32
	useModelRankingBuilder(t, func(rangeKey string) (modelRankingPayload, error) {
		builds.Add(1)
		return modelRankingPayload{Range: rangeKey, GeneratedAt: 2}, nil
	})

	// 2 分钟前的缓存：短区间已过期要重算，year / all 还在有效期内。
	for _, rangeKey := range []string{"today", "week", "month"} {
		seedModelRankingCache(rangeKey, 2*time.Minute)
		before := builds.Load()
		require.EqualValues(t, 2, requestModelRanking(t, "?range="+rangeKey).Data.GeneratedAt, rangeKey)
		require.Equal(t, before+1, builds.Load(), rangeKey)
	}
	for _, rangeKey := range []string{"year", "all"} {
		seedModelRankingCache(rangeKey, 2*time.Minute)
		before := builds.Load()
		require.EqualValues(t, 1, requestModelRanking(t, "?range="+rangeKey).Data.GeneratedAt, rangeKey)
		require.Equal(t, before, builds.Load(), rangeKey)
	}

	// 11 分钟前的缓存：year / all 也过期了。
	for _, rangeKey := range []string{"year", "all"} {
		seedModelRankingCache(rangeKey, 11*time.Minute)
		before := builds.Load()
		require.EqualValues(t, 2, requestModelRanking(t, "?range="+rangeKey).Data.GeneratedAt, rangeKey)
		require.Equal(t, before+1, builds.Load(), rangeKey)
	}
}

// 重算失败不进缓存：本次请求报错，下一次请求重新计算。
func TestGetModelRankingDoesNotCacheFailures(t *testing.T) {
	var builds atomic.Int32
	useModelRankingBuilder(t, func(rangeKey string) (modelRankingPayload, error) {
		if builds.Add(1) == 1 {
			return modelRankingPayload{}, errors.New("quota data unavailable")
		}
		return modelRankingPayload{Range: rangeKey, GeneratedAt: 7}, nil
	})

	failed := requestModelRanking(t, "?range=all")
	require.False(t, failed.Success)
	require.Equal(t, "quota data unavailable", failed.Message)

	recovered := requestModelRanking(t, "?range=all")
	require.True(t, recovered.Success)
	require.EqualValues(t, 7, recovered.Data.GeneratedAt)
	require.EqualValues(t, 2, builds.Load())
}

// 重算 panic 时只让这一批请求失败：不能带崩进程，不进缓存，下一次请求重新计算。
func TestGetModelRankingRecoversFromRebuildPanic(t *testing.T) {
	var builds atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	useModelRankingBuilder(t, func(rangeKey string) (modelRankingPayload, error) {
		if builds.Add(1) == 1 {
			close(started)
			<-release
			panic("boom")
		}
		return modelRankingPayload{Range: rangeKey, GeneratedAt: 9}, nil
	})

	// 两个并发请求等同一次重算：有等待者时 singleflight 会在新 goroutine 里重新 panic，
	// 没有 recover 的话测试进程会直接退出。
	type outcome struct {
		response modelRankingResponse
		err      error
	}
	results := make(chan outcome, 2)
	for range 2 {
		go func() {
			response, err := fetchModelRanking("?range=month")
			results <- outcome{response: response, err: err}
		}()
	}
	<-started
	time.Sleep(100 * time.Millisecond) // 让第二个请求排上队
	close(release)
	for range 2 {
		result := <-results
		require.NoError(t, result.err)
		require.False(t, result.response.Success)
		require.Equal(t, "model ranking rebuild failed", result.response.Message)
	}

	recovered := requestModelRanking(t, "?range=month")
	require.True(t, recovered.Success)
	require.EqualValues(t, 9, recovered.Data.GeneratedAt)
}
