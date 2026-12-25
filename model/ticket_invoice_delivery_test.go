package model

import (
	"errors"
	"testing"

	"eflow.local/new-api/common"
	"github.com/stretchr/testify/require"
)

func TestDeliverTicketInvoice(t *testing.T) {
	db := useModelIntegrationTestDB(t, &Ticket{}, &TicketInvoice{}, &TicketAttachment{}, &TicketMessage{})
	ticket := Ticket{UserId: 7, Type: TicketTypeInvoice, Status: TicketStatusOpen, Subject: "invoice"}
	require.NoError(t, db.Create(&ticket).Error)
	invoice := TicketInvoice{TicketId: ticket.Id, UserId: 7, CompanyName: "c", TaxNumber: "t", Email: "user@example.com", TopUpOrderIds: "[1]", InvoiceStatus: InvoiceStatusPending}
	require.NoError(t, db.Create(&invoice).Error)
	admin := &User{Id: 1, Role: common.RoleAdminUser, Username: "admin"}
	var ids []int
	for i := 0; i < 3; i++ {
		a := TicketAttachment{UserId: 1, FileName: "qr.png", StoredName: "qr.png", StorageKey: "qr"}
		require.NoError(t, db.Create(&a).Error)
		ids = append(ids, a.Id)
	}
	calls := 0
	deliver := func(result error) (bool, error) {
		return DeliverTicketInvoice(ticket.Id, invoice.Id, admin, ids, 2, func(email string) error {
			require.Equal(t, invoice.Email, email)
			calls++
			return result
		})
	}
	for _, failure := range []error{errors.New("smtp refused"), common.ErrSMTPReceiptUnknown} {
		accepted, err := deliver(failure)
		require.ErrorIs(t, err, failure)
		require.Equal(t, failure == common.ErrSMTPReceiptUnknown, accepted)
		var count int64
		require.NoError(t, db.Model(&TicketMessage{}).Count(&count).Error)
		require.Zero(t, count)
		require.NoError(t, db.First(&ticket, ticket.Id).Error)
		require.Equal(t, TicketStatusOpen, ticket.Status)
	}
	accepted, err := deliver(nil)
	require.NoError(t, err)
	require.True(t, accepted)
	require.NoError(t, db.First(&ticket, ticket.Id).Error)
	require.Equal(t, TicketStatusClosed, ticket.Status)
	require.NoError(t, db.First(&invoice, invoice.Id).Error)
	require.Equal(t, InvoiceStatusIssued, invoice.InvoiceStatus)
	var msgs, bound int64
	require.NoError(t, db.Model(&TicketMessage{}).Count(&msgs).Error)
	require.EqualValues(t, 2, msgs)
	require.NoError(t, db.Model(&TicketAttachment{}).Where("ticket_id = ? AND message_id > 0", ticket.Id).Count(&bound).Error)
	require.EqualValues(t, 3, bound)
	_, err = deliver(nil)
	require.ErrorIs(t, err, ErrTicketInvoiceStatusTransition)
	require.Equal(t, 3, calls)
}
