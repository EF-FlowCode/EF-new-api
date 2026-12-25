package controller

// eflow: 离线导出文件下载（GET /api/log/export/download/:id）。必须登录，只有发起导出的
// 账号能下；不存在、已清理或不是本人的文件统一返回 404，过期返回 410。文件按流式回传
// （http.ServeContent，支持断点续传），不整份读进内存。文件存放与清理见 service/log_export_store.go。

import (
	"errors"
	"net/http"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/service"

	"github.com/gin-gonic/gin"
)

func DownloadLogExport(c *gin.Context) {
	f, meta, err := service.OpenLogExportFile(c.Param("id"), c.GetInt("id"), time.Now())
	if err != nil {
		if errors.Is(err, service.ErrLogExportExpired) {
			common.ApiErrorStatus(c, http.StatusGone, common.NewMessage("This download link has expired. Please export again"))
			return
		}
		common.ApiErrorStatus(c, http.StatusNotFound, common.NewMessage("The export file does not exist or has been deleted"))
		return
	}
	defer f.Close()
	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", "attachment; filename=\""+meta.Filename+"\"")
	c.Header("Cache-Control", "private, no-store")
	http.ServeContent(c.Writer, c.Request, meta.Filename, time.Unix(meta.CreatedAt, 0), f)
}
