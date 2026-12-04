package service

import (
	"testing"

	"eflow.local/new-api/model"
)

func TestTicketLinkFollowsRecipientRole(t *testing.T) {
	tests := []struct {
		name          string
		serverAddress string
		ticketId      int
		isAdmin       bool
		want          string
	}{
		{name: "user detail", serverAddress: "https://a.example", ticketId: 42, want: "https://a.example/tickets/42"},
		{name: "staff detail", serverAddress: "https://a.example", ticketId: 42, isAdmin: true, want: "https://a.example/admin-tickets/42"},
		{name: "trailing slash", serverAddress: "https://a.example/", ticketId: 7, want: "https://a.example/tickets/7"},
		{name: "user list fallback", serverAddress: "https://a.example", want: "https://a.example/tickets"},
		{name: "staff list fallback", serverAddress: "https://a.example", isAdmin: true, want: "https://a.example/admin-tickets"},
		{name: "no server address", ticketId: 42, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ticketLink(tt.serverAddress, tt.ticketId, tt.isAdmin); got != tt.want {
				t.Fatalf("ticketLink(%q, %d, %v) = %q, want %q", tt.serverAddress, tt.ticketId, tt.isAdmin, got, tt.want)
			}
		})
	}
}

func TestTicketEmailActionURLMatchesFrontendRoutes(t *testing.T) {
	ticket := &model.Ticket{Id: 42}

	userVars := buildTicketVars(ticket, nil, false, "status", "https://a.example")
	if got := userVars["action_url"]; got != "https://a.example/tickets/42" {
		t.Fatalf("user ticket action_url = %q", got)
	}
	staffVars := buildTicketVars(ticket, nil, true, "new", "https://a.example")
	if got := staffVars["action_url"]; got != "https://a.example/admin-tickets/42" {
		t.Fatalf("staff ticket action_url = %q", got)
	}
}

func TestTopUpEmailActionURLPointsToTopupHistory(t *testing.T) {
	for _, forAdmin := range []bool{false, true} {
		vars := buildTopUpVars(&model.TopUp{}, &model.User{}, forAdmin, "https://a.example/")
		if got := vars["action_url"]; got != "https://a.example/topup-history" {
			t.Fatalf("top-up action_url (forAdmin=%v) = %q", forAdmin, got)
		}
	}
	if got := paymentActionURL(""); got != "" {
		t.Fatalf("paymentActionURL with empty server address = %q, want empty", got)
	}
}
