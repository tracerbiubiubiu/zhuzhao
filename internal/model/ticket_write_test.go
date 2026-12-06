package model

import "testing"

func TestTicketAllowsCCAndAttachmentWrites(t *testing.T) {
	for status, want := range map[string]bool{"closed": false, "rejected": false, "cancelled": false, "open": true, "assigned": true, "in_progress": true, "pending_verify": true, "custom_step": true} {
		t.Run(status, func(t *testing.T) {
			ticket := Ticket{Status: status}
			if got := ticket.AllowsCCAndAttachmentWrites(); got != want {
				t.Errorf("AllowsCCAndAttachmentWrites() = %v, want %v", got, want)
			}
		})
	}
}
