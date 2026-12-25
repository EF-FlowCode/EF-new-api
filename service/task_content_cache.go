package service

// eflow: 插件任务成片本机缓存。
//
// 任务一成功（worker 轮询判定 SUCCESS），就在后台把成片拉到共享卷
// TASK_CONTENT_CACHE_DIR（默认 /data/task-content，green / blue / worker 共用），
// 保留 TASK_CONTENT_CACHE_TTL_HOURS（默认 24）小时后删除。/v1/videos/{id}/content
// 优先从这里发送：完整文件走 http.ServeContent（带长度、支持 Range / HEAD）；
// 还在下载时先发响应头（总长度来自探测），再按已连续写好的字节边下边发。
//
// 为什么要这样：上游下载节点可能离服务器很远，例如 RTT 约 250ms 时，
// 单连接约 110 KB/s（5.7 MB 要 52 秒），8 个 Range 连接约 250 KB/s（23 秒）。
// 用户点下载时视频多半已经在本机，直接秒下；上游链接过期也不受影响。
//
// 文件（以任务数据库 id 命名，不拼接任何外部输入）：
//   <id>.part      下载中的数据（按偏移写入）
//   <id>.progress  {total, contiguous, content_type, updated_at}，原子替换；跨容器判断进度与存活
//   <id>.mp4       完成的数据（.part 改名而来）
//   <id>.json      完成元数据 {task_id, content_type, size, created_at}

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/logger"
	"eflow.local/new-api/model"
	management "eflow.local/new-api/service/taskplugin"
)

var (
	taskContentCacheDir         = defaultTaskContentCacheDir()
	taskContentCacheTTL         = time.Duration(common.GetEnvOrDefault("TASK_CONTENT_CACHE_TTL_HOURS", 24)) * time.Hour
	taskContentChunkSize  int64 = 1 << 20
	taskContentWorkers          = 8
	taskContentAttempts         = 3
	taskContentIdle             = 60 * time.Second
	taskContentTotal            = 30 * time.Minute
	taskContentStaleAfter       = 90 * time.Second
	taskContentFollowTick       = 300 * time.Millisecond
	taskContentMaxParallel      = make(chan struct{}, 3) // 每个进程同时下载的任务数
	taskContentInflight   sync.Map                       // 本进程正在下载的任务 id
)

// ConfigureTaskContentCacheForTest 供测试指定缓存目录（"" 关闭）与分块大小，返回恢复函数。
func ConfigureTaskContentCacheForTest(dir string, chunkSize int64) func() {
	oldDir, oldChunk, oldTick := taskContentCacheDir, taskContentChunkSize, taskContentFollowTick
	taskContentCacheDir = dir
	if chunkSize > 0 {
		taskContentChunkSize = chunkSize
	}
	taskContentFollowTick = 20 * time.Millisecond
	return func() { taskContentCacheDir, taskContentChunkSize, taskContentFollowTick = oldDir, oldChunk, oldTick }
}

// TaskContentCached 报告任务成片是否已完整缓存（测试与排障用）。
func TaskContentCached(id int64) bool {
	f, _, ok := openCachedTaskContent(id)
	if f != nil {
		f.Close()
	}
	return ok
}

func defaultTaskContentCacheDir() string {
	if dir := strings.TrimSpace(os.Getenv("TASK_CONTENT_CACHE_DIR")); dir != "" {
		if dir == "off" {
			return ""
		}
		return dir
	}
	if info, err := os.Stat("/data"); err == nil && info.IsDir() {
		return "/data/task-content"
	}
	return ""
}

type taskContentMeta struct {
	TaskID      string `json:"task_id"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	CreatedAt   int64  `json:"created_at"`
}

type taskContentProgress struct {
	Total       int64  `json:"total"` // -1：上游没给长度（不支持 Range 的顺序下载）
	Contiguous  int64  `json:"contiguous"`
	ContentType string `json:"content_type"`
	UpdatedAt   int64  `json:"updated_at"` // UnixMilli
}

// taskContentCacheable：只缓存插件任务的默认视频成片；vertex-ai 的 data: 成片已在库里。
func taskContentCacheable(task *model.Task, artifactKey ...string) bool {
	if taskContentCacheDir == "" || task == nil || task.ID <= 0 || task.PrivateData.Plugin == nil {
		return false
	}
	if task.PrivateData.Plugin.Key == "vertex-ai" {
		return false
	}
	return len(artifactKey) == 0 || artifactKey[0] == "" || artifactKey[0] == "video"
}

func taskContentPath(id int64, ext string) string {
	return filepath.Join(taskContentCacheDir, strconv.FormatInt(id, 10)+ext)
}

func readTaskContentMeta(id int64) (*taskContentMeta, error) {
	raw, err := os.ReadFile(taskContentPath(id, ".json"))
	if err != nil {
		return nil, err
	}
	var meta taskContentMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return nil, err
	}
	return &meta, nil
}

func readTaskContentProgress(id int64) (*taskContentProgress, error) {
	raw, err := os.ReadFile(taskContentPath(id, ".progress"))
	if err != nil {
		return nil, err
	}
	var p taskContentProgress
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

func writeJSONAtomic(path string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.%d.tmp", path, time.Now().UnixNano())
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func removeTaskContent(id int64, exts ...string) {
	for _, ext := range exts {
		_ = os.Remove(taskContentPath(id, ext))
	}
}

// openCachedTaskContent 返回未过期的完整缓存；过期的顺手删掉。
func openCachedTaskContent(id int64) (*os.File, *taskContentMeta, bool) {
	meta, err := readTaskContentMeta(id)
	if err != nil {
		return nil, nil, false
	}
	if time.Since(time.Unix(meta.CreatedAt, 0)) > taskContentCacheTTL {
		removeTaskContent(id, ".mp4", ".json")
		return nil, nil, false
	}
	f, err := os.Open(taskContentPath(id, ".mp4"))
	if err != nil {
		return nil, nil, false
	}
	if info, err := f.Stat(); err != nil || info.Size() != meta.Size {
		_ = f.Close()
		return nil, nil, false
	}
	return f, meta, true
}

// claimTaskContentDownload 用 O_EXCL 创建 .part 抢下载权；别的容器的下载已停滞（进度超时）就接手。
func claimTaskContentDownload(id int64) (*os.File, bool) {
	if err := os.MkdirAll(taskContentCacheDir, 0o700); err != nil {
		return nil, false
	}
	for attempt := 0; attempt < 2; attempt++ {
		f, err := os.OpenFile(taskContentPath(id, ".part"), os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			return f, true
		}
		if !errors.Is(err, os.ErrExist) || !taskContentDownloadStale(id) {
			return nil, false
		}
		removeTaskContent(id, ".part", ".progress")
	}
	return nil, false
}

func taskContentDownloadStale(id int64) bool {
	if _, inflight := taskContentInflight.Load(id); inflight {
		return false
	}
	last := time.Time{}
	if p, err := readTaskContentProgress(id); err == nil {
		last = time.UnixMilli(p.UpdatedAt)
	} else if info, err := os.Stat(taskContentPath(id, ".part")); err == nil {
		last = info.ModTime()
	}
	return time.Since(last) > taskContentStaleAfter
}

// PrefetchTaskContent：任务成功后后台拉取成片（不阻塞调用方）。
func PrefetchTaskContent(task *model.Task) {
	if !taskContentCacheable(task) {
		return
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				logger.LogError(context.Background(), fmt.Sprintf("task content prefetch panic for task %d: %v", task.ID, r))
			}
		}()
		if _, _, ok := openCachedTaskContent(task.ID); ok {
			return
		}
		channel, err := model.CacheGetChannel(task.ChannelId)
		if err != nil {
			return
		}
		startTaskContentDownload(task, channel)
	}()
}

// startTaskContentDownload 抢到下载权就在后台下载；已有人在下或已缓存则什么都不做。
func startTaskContentDownload(task *model.Task, channel *model.Channel) bool {
	if _, loaded := taskContentInflight.LoadOrStore(task.ID, struct{}{}); loaded {
		return true
	}
	part, ok := claimTaskContentDownload(task.ID)
	if !ok {
		taskContentInflight.Delete(task.ID)
		return false
	}
	// 抢到就立刻写进度并在排队期间保持心跳，免得别的容器把它当成停滞接手。
	queued := func() {
		_ = writeJSONAtomic(taskContentPath(task.ID, ".progress"), taskContentProgress{UpdatedAt: time.Now().UnixMilli()})
	}
	queued()
	go func() {
		defer taskContentInflight.Delete(task.ID)
		ticker := time.NewTicker(10 * time.Second)
	wait:
		for {
			select {
			case taskContentMaxParallel <- struct{}{}:
				break wait
			case <-ticker.C:
				queued()
			}
		}
		ticker.Stop()
		defer func() { <-taskContentMaxParallel }()
		started := time.Now()
		size, err := downloadTaskContent(task, channel, part)
		if err != nil {
			removeTaskContent(task.ID, ".part", ".progress")
			logger.LogWarn(context.Background(), fmt.Sprintf("task content cache: task %s download failed after %s: %v", task.TaskID, time.Since(started).Round(time.Second), err))
			return
		}
		logger.LogInfo(context.Background(), fmt.Sprintf("task content cache: task %s cached %d bytes in %s", task.TaskID, size, time.Since(started).Round(time.Second)))
	}()
	return true
}

// taskContentOpener 与 controller.serveTaskPluginContent 用同一套插件凭据和 URL 策略。
// 渠道设置 content_host 会替换下载地址的源（并对该源豁免端口限制），content_connections 决定连接数。
func taskContentOpener(ctx context.Context, task *model.Task, channel *model.Channel) (func(context.Context, string) (*http.Response, error), func(), error) {
	setting := channel.GetSetting()
	executor, err := NewTaskPluginHTTPExecutorForChannel(setting.Proxy, channel.GetBaseURL(), setting.ContentHost)
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() {}
	if setting.Proxy != "" {
		cleanup = executor.Client.CloseIdleConnections
	}
	if err := management.Default.CheckProductionEnabled(ctx, channel.Id); err != nil {
		cleanup()
		return nil, nil, err
	}
	base := channel.GetBaseURL()
	if base == "" {
		base = constant.GetChannelBaseURL(channel.Type)
	}
	env, err := PrepareTaskPluginAuth(ctx, channel.Type, base, task.PrivateData.Key, channel.Other, executor)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	plan, err := management.Default.PrepareTaskQueries(ctx, []int64{task.ID}, map[int]management.TaskQueryEnvironment{channel.Id: env})
	if err != nil || len(plan.Queries) != 1 {
		cleanup()
		return nil, nil, errors.New("content identity is unavailable")
	}
	open, err := plan.Queries[0].ContentOpenerWithURL(ctx, executor, setting.ContentURL)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return open, cleanup, nil
}

// taskContentConnections：渠道设置的成片下载连接数，未设置时默认 taskContentWorkers。
func taskContentConnections(channel *model.Channel) int {
	if n := channel.GetSetting().ContentConnections; n > 0 {
		return n
	}
	return taskContentWorkers
}

type taskContentWriter struct {
	id          int64
	file        *os.File
	mu          sync.Mutex
	total       int64
	contentType string
	done        map[int64]bool // 已写完的分块起点
	contiguous  int64
	lastWrite   time.Time
}

func (w *taskContentWriter) publish(force bool) {
	if !force && time.Since(w.lastWrite) < 500*time.Millisecond {
		return
	}
	w.lastWrite = time.Now()
	_ = writeJSONAtomic(taskContentPath(w.id, ".progress"), taskContentProgress{
		Total: w.total, Contiguous: w.contiguous, ContentType: w.contentType, UpdatedAt: time.Now().UnixMilli(),
	})
}

// sequentialAdvance：顺序下载时每写入一批就推进连续字节数。
func (w *taskContentWriter) sequentialAdvance(n int64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.contiguous += n
	w.publish(false)
}

// chunkDone：分块写完后，把连续前缀推进到第一个缺口。
func (w *taskContentWriter) chunkDone(start int64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.done[start] = true
	for w.contiguous < w.total && w.done[w.contiguous] {
		w.contiguous = min(w.contiguous+taskContentChunkSize, w.total)
	}
	w.publish(false)
}

// heartbeat：分块之间可能几十秒没有推进，定期刷新 updated_at，避免被别的容器判成停滞。
func (w *taskContentWriter) heartbeat() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.publish(true)
}

func downloadTaskContent(task *model.Task, channel *model.Channel, part *os.File) (int64, error) {
	defer part.Close()
	ctx, cancel := context.WithTimeout(context.Background(), taskContentTotal)
	defer cancel()
	open, cleanup, err := taskContentOpener(ctx, task, channel)
	if err != nil {
		return 0, err
	}
	defer cleanup()

	w := &taskContentWriter{id: task.ID, file: part, done: map[int64]bool{}}
	stopBeat := make(chan struct{})
	defer close(stopBeat)
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopBeat:
				return
			case <-ticker.C:
				w.heartbeat()
			}
		}
	}()

	// 探测：请求第一个分块。206 + Content-Range 说明支持分段，否则按 200 顺序下载整份。
	// 渠道设为单连接（content_connections=1）时直接整份顺序下载：每个分块都要单独回源等首字节，
	// 对 seedance 的 IP:8443 下载源，单连接 1.17 MB 2.5 秒，8 连接分块反而 14 秒。
	connections := taskContentConnections(channel)
	var first *http.Response
	if connections == 1 {
		first, err = openTaskContentWhole(ctx, open)
	} else {
		first, err = openTaskContentRange(ctx, open, 0, taskContentChunkSize-1)
	}
	if err != nil {
		return 0, err
	}
	w.contentType = first.Header.Get("Content-Type")
	if w.contentType == "" {
		w.contentType = "application/octet-stream" // 跟随方以内容类型非空作为“探测完成”
	}
	total := int64(-1)
	if first.StatusCode == http.StatusPartialContent {
		total = contentRangeTotal(first.Header.Get("Content-Range"))
		if total <= 0 {
			first.Body.Close()
			return 0, errors.New("invalid Content-Range")
		}
	} else if first.ContentLength > 0 && first.Header.Get("Content-Encoding") == "" {
		total = first.ContentLength
	}
	w.total = total
	w.heartbeat()

	if first.StatusCode != http.StatusPartialContent {
		n, err := copyTaskContent(ctx, part, first.Body, 0, w.sequentialAdvance)
		first.Body.Close()
		if err != nil {
			return 0, err
		}
		if total > 0 && n != total {
			return 0, fmt.Errorf("short body: %d of %d bytes", n, total)
		}
		w.total = n
		return finishTaskContent(task, w)
	}

	// 分段并行：第一个分块已在手；其余分块按顺序领取，保证前面的先写完、边下边发能尽快推进。
	firstErr := writeTaskContentChunk(ctx, part, first, 0, min(taskContentChunkSize, total))
	first.Body.Close()
	if firstErr != nil {
		if err := fetchTaskContentChunk(ctx, open, part, 0, total); err != nil {
			return 0, err
		}
	}
	w.chunkDone(0)
	var (
		next   int64 = taskContentChunkSize
		nextMu sync.Mutex
		failed error
		wg     sync.WaitGroup
	)
	take := func() (int64, bool) {
		nextMu.Lock()
		defer nextMu.Unlock()
		if failed != nil || next >= total {
			return 0, false
		}
		start := next
		next += taskContentChunkSize
		return start, true
	}
	workers := min(connections, int((total+taskContentChunkSize-1)/taskContentChunkSize))
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				start, ok := take()
				if !ok {
					return
				}
				if err := fetchTaskContentChunk(ctx, open, part, start, total); err != nil {
					nextMu.Lock()
					if failed == nil {
						failed = err
					}
					nextMu.Unlock()
					cancel()
					return
				}
				w.chunkDone(start)
			}
		}()
	}
	wg.Wait()
	if failed != nil {
		return 0, failed
	}
	if w.contiguous != total {
		return 0, fmt.Errorf("incomplete: %d of %d bytes", w.contiguous, total)
	}
	return finishTaskContent(task, w)
}

func finishTaskContent(task *model.Task, w *taskContentWriter) (int64, error) {
	if err := w.file.Sync(); err != nil {
		return 0, err
	}
	meta := taskContentMeta{TaskID: task.TaskID, ContentType: w.contentType, Size: w.total, CreatedAt: time.Now().Unix()}
	if err := writeJSONAtomic(taskContentPath(task.ID, ".json"), meta); err != nil {
		return 0, err
	}
	if err := os.Rename(taskContentPath(task.ID, ".part"), taskContentPath(task.ID, ".mp4")); err != nil {
		removeTaskContent(task.ID, ".json")
		return 0, err
	}
	// 跟随方读到 contiguous == total 即可发完；留一份最终进度再删除。
	w.mu.Lock()
	w.contiguous = w.total
	w.publish(true)
	w.mu.Unlock()
	removeTaskContent(task.ID, ".progress")
	return w.total, nil
}

func contentRangeTotal(value string) int64 {
	// bytes 0-1048575/5704541
	slash := strings.LastIndexByte(value, '/')
	if slash < 0 || !strings.HasPrefix(strings.TrimSpace(value), "bytes ") {
		return -1
	}
	total, err := strconv.ParseInt(strings.TrimSpace(value[slash+1:]), 10, 64)
	if err != nil {
		return -1
	}
	return total
}

// openTaskContentWhole 不带 Range 整份打开（单连接模式）。
func openTaskContentWhole(ctx context.Context, open func(context.Context, string) (*http.Response, error)) (*http.Response, error) {
	resp, err := open(ctx, "")
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("content provider returned HTTP %d", resp.StatusCode)
	}
	return resp, nil
}

func openTaskContentRange(ctx context.Context, open func(context.Context, string) (*http.Response, error), start, end int64) (*http.Response, error) {
	resp, err := open(ctx, fmt.Sprintf("bytes=%d-%d", start, end))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		resp.Body.Close()
		return nil, fmt.Errorf("content provider returned HTTP %d", resp.StatusCode)
	}
	return resp, nil
}

// fetchTaskContentChunk 下载 [start, start+chunk) 并写到对应偏移，失败重试。
func fetchTaskContentChunk(ctx context.Context, open func(context.Context, string) (*http.Response, error), part *os.File, start, total int64) error {
	length := min(taskContentChunkSize, total-start)
	var last error
	for attempt := 0; attempt < taskContentAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		resp, err := openTaskContentRange(ctx, open, start, start+length-1)
		if err == nil {
			if resp.StatusCode != http.StatusPartialContent || !strings.HasPrefix(resp.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", start)) {
				err = errors.New("provider ignored the byte range")
			} else {
				err = writeTaskContentChunk(ctx, part, resp, start, length)
			}
			resp.Body.Close()
			if err == nil {
				return nil
			}
		}
		last = err
	}
	return last
}

func writeTaskContentChunk(ctx context.Context, part *os.File, resp *http.Response, start, length int64) error {
	n, err := copyTaskContent(ctx, part, io.LimitReader(resp.Body, length), start, nil)
	if err != nil {
		return err
	}
	if n != length {
		return fmt.Errorf("short range: %d of %d bytes", n, length)
	}
	return nil
}

// copyTaskContent 从 r 读出写到 part 的 offset 处；60 秒没有新数据就放弃。
func copyTaskContent(ctx context.Context, part *os.File, r io.Reader, offset int64, advance func(int64)) (int64, error) {
	readCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	idle := time.AfterFunc(taskContentIdle, cancel)
	defer idle.Stop()
	type result struct {
		n   int
		err error
	}
	buf := make([]byte, 64<<10)
	var written int64
	for {
		ch := make(chan result, 1)
		go func() {
			n, err := r.Read(buf)
			ch <- result{n, err}
		}()
		var res result
		select {
		case res = <-ch:
		case <-readCtx.Done():
			return written, fmt.Errorf("content stalled: %w", readCtx.Err())
		}
		if res.n > 0 {
			idle.Reset(taskContentIdle)
			if _, err := part.WriteAt(buf[:res.n], offset+written); err != nil {
				return written, err
			}
			written += int64(res.n)
			if advance != nil {
				advance(int64(res.n))
			}
		}
		if res.err == io.EOF {
			return written, nil
		}
		if res.err != nil {
			return written, res.err
		}
	}
}

// TaskContentStream 描述一次从缓存发送的结果。
type TaskContentStream struct {
	// Complete：完整文件，调用方用 ServeContent 发送。
	File        *os.File
	ModTime     time.Time
	ContentType string
	// Follow：下载中，调用方先发头再调用 FollowTaskContent。
	Following bool
	Total     int64
	id        int64
}

// OpenTaskContentForServe 有完整缓存直接返回；否则确保有人在下载，并等到能发响应头。
// 返回 ok=false 表示缓存不可用（禁用、抢不到也没人下载、探测超时），调用方回退直连上游。
func OpenTaskContentForServe(ctx context.Context, task *model.Task, channel *model.Channel, artifactKey ...string) (*TaskContentStream, bool) {
	if !taskContentCacheable(task, artifactKey...) {
		return nil, false
	}
	if f, meta, ok := openCachedTaskContent(task.ID); ok {
		info, _ := f.Stat()
		return &TaskContentStream{File: f, ModTime: info.ModTime(), ContentType: meta.ContentType}, true
	}
	if !startTaskContentDownload(task, channel) && taskContentDownloadStale(task.ID) {
		return nil, false
	}
	// 等探测完成（拿到内容类型与总长度）或下载直接完成。
	deadline := time.Now().Add(taskContentIdle)
	for time.Now().Before(deadline) {
		if f, meta, ok := openCachedTaskContent(task.ID); ok {
			info, _ := f.Stat()
			return &TaskContentStream{File: f, ModTime: info.ModTime(), ContentType: meta.ContentType}, true
		}
		if p, err := readTaskContentProgress(task.ID); err == nil && p.ContentType != "" {
			return &TaskContentStream{Following: true, Total: p.Total, ContentType: p.ContentType, id: task.ID}, true
		}
		if _, err := os.Stat(taskContentPath(task.ID, ".part")); err != nil {
			if _, err := os.Stat(taskContentPath(task.ID, ".json")); err != nil {
				return nil, false // 下载失败已清理
			}
		}
		select {
		case <-ctx.Done():
			return nil, false
		case <-time.After(taskContentFollowTick):
		}
	}
	return nil, false
}

// FollowTaskContent 边下边发：按连续字节数从 .part（或已改名的 .mp4）读出写给 w。
// 返回 nil 表示发完；下载失败 / 停滞 / 客户端断开返回错误，调用方应中断连接。
func FollowTaskContent(ctx context.Context, s *TaskContentStream, w io.Writer, flush func()) error {
	var f *os.File
	defer func() {
		if f != nil {
			f.Close()
		}
	}()
	openData := func() *os.File {
		if file, err := os.Open(taskContentPath(s.id, ".part")); err == nil {
			return file
		}
		if file, err := os.Open(taskContentPath(s.id, ".mp4")); err == nil {
			return file
		}
		return nil
	}
	var sent int64
	buf := make([]byte, 256<<10)
	lastProgress := time.Now()
	for {
		contiguous, total, finished := int64(-1), s.Total, false
		if meta, err := readTaskContentMeta(s.id); err == nil {
			contiguous, total, finished = meta.Size, meta.Size, true
		} else if p, err := readTaskContentProgress(s.id); err == nil {
			contiguous, total = p.Contiguous, p.Total
			if time.Since(time.UnixMilli(p.UpdatedAt)) > taskContentStaleAfter {
				return errors.New("download stalled")
			}
		} else if _, err := os.Stat(taskContentPath(s.id, ".part")); err != nil {
			return errors.New("download failed")
		}
		if f == nil {
			f = openData()
		}
		for f != nil && sent < contiguous {
			n, err := f.ReadAt(buf[:min(int64(len(buf)), contiguous-sent)], sent)
			if n > 0 {
				if _, werr := w.Write(buf[:n]); werr != nil {
					return werr
				}
				sent += int64(n)
				lastProgress = time.Now()
			}
			if err != nil && err != io.EOF {
				return err
			}
			if n == 0 {
				break
			}
		}
		if flush != nil {
			flush()
		}
		if finished && sent >= total {
			return nil
		}
		if total > 0 && sent >= total {
			return nil
		}
		if time.Since(lastProgress) > taskContentStaleAfter {
			return errors.New("download stalled")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(taskContentFollowTick):
		}
	}
}

// StartTaskContentCacheJanitor 定期删除过期成片与中断残留。
func StartTaskContentCacheJanitor() {
	if taskContentCacheDir == "" {
		return
	}
	go func() {
		for {
			cleanupTaskContentCache(time.Now())
			time.Sleep(30 * time.Minute)
		}
	}()
}

func cleanupTaskContentCache(now time.Time) {
	entries, err := os.ReadDir(taskContentCacheDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		id, err := strconv.ParseInt(strings.SplitN(name, ".", 2)[0], 10, 64)
		if err != nil {
			continue
		}
		switch {
		case strings.HasSuffix(name, ".json"):
			if meta, err := readTaskContentMeta(id); err != nil || now.Sub(time.Unix(meta.CreatedAt, 0)) > taskContentCacheTTL {
				removeTaskContent(id, ".mp4", ".json")
			}
		case strings.HasSuffix(name, ".part"):
			if _, inflight := taskContentInflight.Load(id); !inflight && taskContentDownloadStale(id) {
				removeTaskContent(id, ".part", ".progress")
			}
		case strings.HasSuffix(name, ".mp4"):
			if _, err := os.Stat(taskContentPath(id, ".json")); err != nil {
				if info, err := entry.Info(); err == nil && now.Sub(info.ModTime()) > time.Hour {
					removeTaskContent(id, ".mp4")
				}
			}
		case strings.HasSuffix(name, ".tmp"):
			if info, err := entry.Info(); err == nil && now.Sub(info.ModTime()) > time.Hour {
				_ = os.Remove(filepath.Join(taskContentCacheDir, name))
			}
		}
	}
}
