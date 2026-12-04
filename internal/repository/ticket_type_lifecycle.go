package repository

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
)

// These statuses are terminal for statistics and type-level in-flight checks.
// A workflow can still include a legal transition out of a terminal status.
var ticketTerminalStatuses = []string{"closed", "rejected", "cancelled"}

// RequireNoInFlightTicketsTx runs after LockTicketTypeForUpdateTx and before
// the protected write in the same read-committed transaction. The separate
// statement sees an admission that committed while the type row lock waited.
func (r *TicketRepo) RequireNoInFlightTicketsTx(ctx context.Context, tx pgx.Tx, code string) error {
	exists, err := r.HasInFlightTickets(ctx, tx, code)
	if err != nil {
		return err
	}
	if exists {
		return errcode.New(errcode.ErrConflict.Code, "同类型存在在途工单")
	}
	return nil
}

// HasInFlightTickets reports the same business state for a read-only plan.
// An unknown status counts until a terminal status is confirmed.
func (r *TicketRepo) HasInFlightTickets(ctx context.Context, tx pgx.Tx, code string) (bool, error) {
	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM tickets WHERE type_code=$1 AND (status IS NULL OR status <> ALL($2::text[])))
	`, code, ticketTerminalStatuses).Scan(&exists); err != nil {
		return false, fmt.Errorf("check in-flight tickets for type: %w", err)
	}
	return exists, nil
}

// LockTicketTypeReentryTx serializes a return to in-flight with publication.
// Take the shared lock before the ticket lock. Handling uses the ticket's
// bound definition, even when its type has stopped accepting new tickets.
func (r *TicketRepo) LockTicketTypeReentryTx(ctx context.Context, tx pgx.Tx, code, from, to string) error {
	if !slices.Contains(ticketTerminalStatuses, from) || slices.Contains(ticketTerminalStatuses, to) {
		return nil
	}
	var locked string
	err := tx.QueryRow(ctx, `SELECT code FROM ticket_types WHERE code=$1 FOR SHARE`, code).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return errcode.ErrTicketTypeNotFound
	}
	return err
}
