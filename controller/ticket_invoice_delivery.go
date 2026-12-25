package controller

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"

	"eflow.local/new-api/common"
	"eflow.local/new-api/model"
	"eflow.local/new-api/service/attachment"
	"eflow.local/new-api/setting"
	"github.com/gin-gonic/gin"
)

// DeliverTicketInvoice 仅由管理员在人工确认后调用。收件地址由锁定的申请决定。
func DeliverTicketInvoice(c *gin.Context) {
	ticketID, ok := parseTicketID(c)
	if !ok {
		return
	}
	var req struct {
		InvoiceID int      `json:"invoice_id"`
		Images    [][]byte `json:"images"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 28<<20)
	fail := func(code string) {
		c.JSON(http.StatusOK, gin.H{"success": false, "code": code})
	}
	if c.ShouldBindJSON(&req) != nil || req.InvoiceID <= 0 || len(req.Images) == 0 || len(req.Images) > 50 {
		fail("INVALID_IMAGES")
		return
	}
	admin, err := getTicketCurrentUser(c)
	if err != nil || admin.Role < common.RoleAdminUser {
		fail("FORBIDDEN")
		return
	}
	invoice, err := model.GetTicketInvoiceByTicketId(ticketID)
	if err != nil || invoice.Id != req.InvoiceID || invoice.InvoiceStatus != model.InvoiceStatusPending {
		fail("NOT_PENDING")
		return
	}
	settings := setting.GetTicketAttachmentSettings()
	storage, err := attachment.CurrentWithSettings(settings)
	if err != nil || !settings.Enabled {
		fail("STORAGE_ERROR")
		return
	}
	remaining := min(int64(20<<20), common.GetTicketNotificationSettings().ReplyAttachmentMaxBytes)
	seen := make(map[[32]byte]bool)
	var ids []int
	var images []common.EmailAttachment
	for i, data := range req.Images {
		remaining -= int64(len(data))
		hash := sha256.Sum256(data)
		mime := http.DetectContentType(data)
		ext := map[string]string{"image/png": "png", "image/jpeg": "jpg", "image/webp": "webp"}[mime]
		if remaining < 0 || ext == "" || seen[hash] {
			fail("INVALID_IMAGES")
			return
		}
		seen[hash] = true
		name := fmt.Sprintf("invoice-%d.%s", i+1, ext)
		check, err := attachment.ValidateWithSettings(settings, name, mime, int64(len(data)), data)
		if err != nil {
			fail("INVALID_IMAGES")
			return
		}
		// 失败时未绑定的附件由现有孤儿清理任务处理。
		record, err := storeTicketAttachment(c.Request.Context(), storage, check, bytes.NewReader(data), int64(len(data)), admin.Id)
		if err != nil {
			fail("STORAGE_ERROR")
			return
		}
		ids = append(ids, record.Id)
		images = append(images, common.EmailAttachment{FileName: name, ContentType: mime, Data: data})
	}
	accepted, err := model.DeliverTicketInvoice(ticketID, req.InvoiceID, admin, ids, settings.MaxCount, func(email string) error {
		if err := c.Request.Context().Err(); err != nil {
			return err
		}
		return common.SendInvoiceImages(email, images)
	})
	if err != nil {
		if accepted {
			common.SysError(fmt.Sprintf("invoice delivery needs review (ticket=%d)", ticketID))
			fail("REVIEW")
		} else {
			fail("NOT_SENT")
		}
		return
	}
	common.ApiSuccess(c, gin.H{"ticket_id": ticketID, "count": len(ids)})
}
