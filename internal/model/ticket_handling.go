package model

type TicketWithdrawRequest struct {
	ID               string `json:"id" binding:"required"`
	ExpectedRevision string `json:"expected_revision" binding:"required"`
	Comment          string `json:"comment,omitempty"`
}

type TicketTransferRequest struct {
	TicketWithdrawRequest
	ToUserID string `json:"to_user_id" binding:"required"`
}

type TicketHandlingCapabilities struct {
	Assign                  *bool `json:"assign,omitempty"`
	Unassign                *bool `json:"unassign,omitempty"`
	Transfer                bool  `json:"transfer"`
	Withdraw                bool  `json:"withdraw"`
	WithdrawCommentRequired bool  `json:"withdraw_comment_required,omitempty"`
}

type TicketHandlingResult struct {
	ID         int64  `json:"id,string"`
	AssignedTo *int64 `json:"assigned_to,string" extensions:"x-nullable"`
	Revision   int64  `json:"revision,string"`
	Status     string `json:"status"`
}
