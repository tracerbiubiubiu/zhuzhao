package ticket

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
)

func assignmentClosed(status string) bool {
	return status == StatusClosed || status == StatusCancelled
}

// Both discovery and Assign evaluate the bound edge only when the operation
// changes state. The command checks terminal states before validating targets.
func (s *Service) assignmentStatus(ctx context.Context, row *model.Ticket, typ *model.TicketType, actor int64, clear bool) (string, transitionCheck) {
	var next string
	switch {
	case row.Status == StatusOpen && !clear:
		next = StatusAssigned
	case row.Status == StatusAssigned && clear:
		next = StatusOpen
	default:
		return row.Status, transitionCheck{}
	}
	sm, err := FromTicketType(typ)
	if err != nil {
		return "", transitionCheck{err: fmt.Errorf("build state machine: %w", err), unknown: true}
	}
	if err := sm.AssertTransition(row.Status, next); err != nil {
		return "", transitionCheck{err: err}
	}
	_, check := s.assessTransitionMeta(ctx, row, next, actor, typ)
	return next, check
}

func (s *Service) assignmentEntry(ctx context.Context, row *model.Ticket, typ *model.TicketType, actor int64, clear bool) *bool {
	if assignmentClosed(row.Status) || (clear && row.AssignedTo == nil) {
		return new(bool)
	}
	_, check := s.assignmentStatus(ctx, row, typ, actor, clear)
	if check.unknown {
		return nil
	}
	allowed := check.err == nil
	return &allowed
}

// A failed optional SQL read must roll back to the savepoint before the GET
// can read the existing fields/actions or commit its owning transaction.
func (s *Service) assignmentCapabilities(ctx context.Context, tx pgx.Tx, row *model.Ticket, typ *model.TicketType, actor int64, ordinaryChecked bool) (*bool, *bool) {
	var assign, unassign *bool
	err := repository.WithIAMSavepoint(ctx, s.db, tx, func(ctx context.Context, child pgx.Tx) error {
		authErr := s.authorizeCheck(ctx, actor, "assign", strconv.FormatInt(row.ID, 10))
		// Resource authorization may tolerate a failed display-name enrichment.
		// Never release an aborted Postgres savepoint into the parent GET.
		if child.Conn().PgConn().TxStatus() == 'E' {
			return errcode.ErrServiceUnavailable
		}
		if authErr != nil {
			return authErr
		}
		if !ordinaryChecked {
			if err := s.requireOrdinaryTicketsTx(ctx, child, row.ID); err != nil {
				return err
			}
		}
		assign = s.assignmentEntry(ctx, row, typ, actor, false)
		unassign = s.assignmentEntry(ctx, row, typ, actor, true)
		if assign == nil || unassign == nil {
			return errAssignmentUndetermined
		}
		return nil
	})
	switch {
	case err == nil, errors.Is(err, errAssignmentUndetermined):
		return assign, unassign
	case errors.Is(err, errcode.ErrNoPermission):
		return new(bool), new(bool)
	default:
		return nil, nil
	}
}

var errAssignmentUndetermined = errors.New("assignment entry could not be evaluated")
