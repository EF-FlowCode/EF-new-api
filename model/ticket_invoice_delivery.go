package model

import (
	"errors"
	"net/mail"
	"strings"

	"eflow.local/new-api/common"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// DeliverTicketInvoice 与后台开具按相同顺序锁定申请和工单。
// 先写入未提交的回复和状态，最后一次有界 SMTP 调用成功才提交。
// 返回 true 表示邮件可能已被接收，此时提交失败也不能直接重试。
func DeliverTicketInvoice(ticketID, invoiceID int, admin *User, ids []int, perReply int, send func(string) error) (bool, error) {
	if len(ids) == 0 || perReply <= 0 {
		return false, ErrTicketInvoiceAttachmentRequired
	}
	accepted := false
	err := DB.Transaction(func(tx *gorm.DB) error {
		lock := clause.Locking{Strength: "UPDATE"}
		var invoice TicketInvoice
		if err := tx.Clauses(lock).Where("ticket_id = ? AND id = ?", ticketID, invoiceID).First(&invoice).Error; err != nil {
			return err
		}
		var ticket Ticket
		if err := tx.Clauses(lock).First(&ticket, ticketID).Error; err != nil {
			return err
		}
		if ticket.Type != TicketTypeInvoice || ticket.UserId != invoice.UserId || ticket.UserId == admin.Id ||
			invoice.InvoiceStatus != InvoiceStatusPending || (ticket.Status != TicketStatusOpen && ticket.Status != TicketStatusProcessing) {
			return ErrTicketInvoiceStatusTransition
		}
		email := strings.TrimSpace(invoice.Email)
		addr, err := mail.ParseAddress(email)
		if err != nil || addr.Address != email || strings.ContainsAny(email, ";\r\n") {
			return ErrTicketInvoiceEmailEmpty
		}
		now := common.GetTimestamp()
		for start := 0; start < len(ids); start += perReply {
			end := min(start+perReply, len(ids))
			msg := TicketMessage{TicketId: ticketID, UserId: admin.Id, Username: admin.Username, Role: admin.Role,
				Content: "发票已开具，二维码已发送至申请邮箱，也可查看本条回复中的图片。", CreatedTime: now}
			if err := tx.Create(&msg).Error; err != nil {
				return err
			}
			if err := BindAttachmentsToMessage(tx, ids[start:end], ticketID, msg.Id, admin.Id); err != nil {
				return err
			}
		}
		if err := tx.Model(&invoice).Updates(map[string]any{"invoice_status": InvoiceStatusIssued, "issued_time": now}).Error; err != nil {
			return err
		}
		updates := map[string]any{"status": TicketStatusClosed, "closed_time": now, "updated_time": now, "admin_id": admin.Id}
		if ticket.AssigneeId == 0 {
			updates["assignee_id"] = admin.Id
		}
		if err := tx.Model(&ticket).Updates(updates).Error; err != nil {
			return err
		}
		err = send(email)
		accepted = err == nil || errors.Is(err, common.ErrSMTPReceiptUnknown)
		return err
	})
	return accepted, err
}
