package service

// eflow: 离线导出的 ZIP 文件存放与清理。
//
// 离线导出不再把 ZIP 作为邮件附件，而是写到共享卷，邮件里只给下载链接：
//   目录：LOG_EXPORT_DIR，默认 /data/log-exports（/data 是 green / blue / worker 共同挂载的卷，
//         任一槽位生成的文件另一槽位都能下载；没有 /data 时退回系统临时目录，供本地开发）。
//   文件：<过期时间 Unix 秒>-<32 位随机十六进制>.zip，元数据同名 .json（发起人、文件名、大小、
//         创建与过期时间）。ID 不可猜，且只接受这一格式，不拼接其它外部输入。
//   有效期：LOG_EXPORT_FILE_TTL_HOURS，默认 24 小时。
//   清理：每个进程每小时扫一遍目录，删掉过期的 ZIP / 元数据和超时未完成的临时文件；
//         多个槽位同时清理也安全，删不存在的文件不报错。
// 不涉及数据库，不改表结构。

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"eflow.local/new-api/common"

	"github.com/bytedance/gopkg/util/gopool"
)

var (
	logExportDirOnce sync.Once
	logExportDir     string
	logExportFileTTL = time.Duration(common.GetEnvOrDefault("LOG_EXPORT_FILE_TTL_HOURS", 24)) * time.Hour

	logExportIDPattern = regexp.MustCompile(`^([0-9]{9,12})-([0-9a-f]{32})$`)

	// ErrLogExportNotFound 表示文件不存在、已被清理，或不属于当前账号（不区分，避免泄露存在性）。
	ErrLogExportNotFound = errors.New("log export file not found")
	// ErrLogExportExpired 表示下载链接已过期。
	ErrLogExportExpired = errors.New("log export file expired")
)

// LogExportMeta 是导出文件的元数据。
type LogExportMeta struct {
	ID        string `json:"id"`
	OwnerID   int    `json:"owner_id"`
	Filename  string `json:"filename"`
	Size      int64  `json:"size"`
	CreatedAt int64  `json:"created_at"`
	ExpiresAt int64  `json:"expires_at"`
}

// LogExportDir 返回导出文件目录。
func LogExportDir() string {
	logExportDirOnce.Do(func() {
		if dir := strings.TrimSpace(os.Getenv("LOG_EXPORT_DIR")); dir != "" {
			logExportDir = dir
			return
		}
		if info, err := os.Stat("/data"); err == nil && info.IsDir() {
			logExportDir = "/data/log-exports"
			return
		}
		logExportDir = filepath.Join(os.TempDir(), "new-api-log-exports")
	})
	return logExportDir
}

// SetLogExportDirForTest 指定导出目录与有效期（测试用），返回恢复函数。
func SetLogExportDirForTest(dir string, ttl time.Duration) func() {
	LogExportDir()
	oldDir, oldTTL := logExportDir, logExportFileTTL
	logExportDir = dir
	if ttl > 0 {
		logExportFileTTL = ttl
	}
	return func() { logExportDir, logExportFileTTL = oldDir, oldTTL }
}

// LogExportFileTTL 返回导出文件有效期。
func LogExportFileTTL() time.Duration { return logExportFileTTL }

func logExportPath(id, ext string) string {
	return filepath.Join(LogExportDir(), id+ext)
}

// writeFileAtomic 先写临时文件再改名，读者不会看到写了一半的文件。
func writeFileAtomic(path string, data []byte) error {
	tmp := fmt.Sprintf("%s.%s.tmp", path, randomHex(4))
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func randomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buf)
}

// SaveLogExportFile 保存一份导出 ZIP，返回元数据（含下载 ID 与过期时间）。ownerID 是发起导出的账号。
func SaveLogExportFile(ownerID int, filename string, data []byte, now time.Time) (*LogExportMeta, error) {
	if err := os.MkdirAll(LogExportDir(), 0o700); err != nil {
		return nil, err
	}
	expires := now.Add(logExportFileTTL)
	meta := &LogExportMeta{
		ID:        strconv.FormatInt(expires.Unix(), 10) + "-" + randomHex(16),
		OwnerID:   ownerID,
		Filename:  filename,
		Size:      int64(len(data)),
		CreatedAt: now.Unix(),
		ExpiresAt: expires.Unix(),
	}
	if err := writeFileAtomic(logExportPath(meta.ID, ".zip"), data); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		return nil, err
	}
	// 元数据最后写：有元数据就说明 ZIP 已经完整落盘。
	if err := writeFileAtomic(logExportPath(meta.ID, ".json"), raw); err != nil {
		_ = os.Remove(logExportPath(meta.ID, ".zip"))
		return nil, err
	}
	return meta, nil
}

// OpenLogExportFile 校验 ID、过期时间与发起人后打开导出 ZIP；调用方负责关闭。
func OpenLogExportFile(id string, ownerID int, now time.Time) (*os.File, *LogExportMeta, error) {
	m := logExportIDPattern.FindStringSubmatch(id)
	if m == nil {
		return nil, nil, ErrLogExportNotFound
	}
	expires, _ := strconv.ParseInt(m[1], 10, 64)
	raw, err := os.ReadFile(logExportPath(id, ".json"))
	if err != nil {
		if now.Unix() > expires {
			return nil, nil, ErrLogExportExpired
		}
		return nil, nil, ErrLogExportNotFound
	}
	var meta LogExportMeta
	if err := json.Unmarshal(raw, &meta); err != nil || meta.ID != id || meta.ExpiresAt != expires {
		return nil, nil, ErrLogExportNotFound
	}
	if meta.OwnerID != ownerID {
		return nil, nil, ErrLogExportNotFound
	}
	if now.Unix() > meta.ExpiresAt {
		return nil, nil, ErrLogExportExpired
	}
	f, err := os.Open(logExportPath(id, ".zip"))
	if err != nil {
		return nil, nil, ErrLogExportNotFound
	}
	return f, &meta, nil
}

// CleanupLogExportFiles 删除过期的导出文件与超过有效期仍未完成的临时文件，返回删除的文件数。
// 可重复执行；多个进程同时清理时，别人先删掉的文件直接跳过。
func CleanupLogExportFiles(now time.Time) (int, error) {
	entries, err := os.ReadDir(LogExportDir())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}
	removed := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		expired := false
		base := strings.TrimSuffix(strings.TrimSuffix(name, ".zip"), ".json")
		if m := logExportIDPattern.FindStringSubmatch(base); m != nil && (strings.HasSuffix(name, ".zip") || strings.HasSuffix(name, ".json")) {
			expires, _ := strconv.ParseInt(m[1], 10, 64)
			expired = now.Unix() > expires
		} else if info, err := entry.Info(); err == nil {
			// 临时文件或不认识的文件：超过有效期就删。
			expired = now.Sub(info.ModTime()) > logExportFileTTL
		}
		if !expired {
			continue
		}
		if err := os.Remove(filepath.Join(LogExportDir(), name)); err == nil {
			removed++
		} else if !errors.Is(err, os.ErrNotExist) {
			common.SysError("log export cleanup: " + err.Error())
		}
	}
	return removed, nil
}

var logExportCleanupOnce sync.Once

// StartLogExportFileCleanup 启动后台清理（每小时一次，进程内只启动一次）。各槽位与 worker 都可以跑。
// 这是常驻循环，不能走 drainpool：drainpool 计入停机排空的 pending，常驻循环会让进程永远排不空，
// 蓝绿切换时旧槽位停不下来、worker 交接超时。
func StartLogExportFileCleanup() {
	logExportCleanupOnce.Do(func() {
		gopool.Go(func() {
			ticker := time.NewTicker(time.Hour)
			defer ticker.Stop()
			for {
				if n, err := CleanupLogExportFiles(time.Now()); err != nil {
					common.SysError("log export cleanup: " + err.Error())
				} else if n > 0 {
					common.SysLog(fmt.Sprintf("log export cleanup: removed %d files", n))
				}
				<-ticker.C
			}
		})
	})
}
