package ticket

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	commentref "github.com/tracerbiubiubiu/zhuzhao/internal/model/comment"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/domainevent"
)

// --- 评论 / 备注 ---

// CreateComment 创建公开回复
func (s *Service) CreateComment(ctx context.Context, req *model.CreateCommentRequest, actorUserID int64) (*model.TicketComment, error) {
	var comment *model.TicketComment
	var ticket *model.Ticket
	err := s.withHTTPCommand(ctx, "comments", actorUserID, func(ctx context.Context, owner pgx.Tx) error {
		var err error
		if err := s.authorizeCheck(ctx, actorUserID, "comment", strconv.FormatInt(req.TicketID, 10)); err != nil {
			return err
		}
		comment = &model.TicketComment{
			TicketID:   req.TicketID,
			UserID:     actorUserID,
			Content:    req.Content,
			IsInternal: false,
		}
		// HC1（A4）：评论与事件同事务落库（事件流供 Phase 3 SLA/通知消费）
		tx := owner
		ownTx := tx == nil
		if ownTx {
			tx, err = s.db.Begin(ctx)
			if err != nil {
				return fmt.Errorf("begin tx: %w", err)
			}
			defer tx.Rollback(ctx)
		}
		// 公开回复与通知事实共用本写事务内的工单版本。先锁票，再写评论及审计，
		// 使并发改票/删票与本次提交有明确顺序；消费者不在提交后回查工单。
		ticket, err = s.ticketRepo.GetByIDForUpdateTx(ctx, tx, req.TicketID)
		if err != nil {
			return err
		}
		if _, _, _, err := s.resolveTicketDefinition(ctx, ticket); err != nil {
			return err
		}
		if err := s.ticketRepo.CreateCommentTx(ctx, tx, comment); err != nil {
			return err
		}
		// 公开回复随建随给可核证据版本（与 GET 评论同一规范形——internal/model/comment）
		comment.EvidenceVersion = commentref.EvidenceVersionToken(comment.CreatedAt, comment.Content)
		if err := s.ticketRepo.CreateEventTx(ctx, tx, &model.TicketEvent{
			TicketID: req.TicketID, UserID: actorUserID, Action: EventComment,
		}); err != nil {
			return err
		}
		if ownTx {
			if err := tx.Commit(ctx); err != nil {
				return fmt.Errorf("commit tx: %w", err)
			}
		}
		return nil
	}, req.TicketID)
	if err != nil {
		return nil, err
	}
	payload := domainevent.Payload{
		"title": ticket.Title, "type_code": ticket.TypeCode,
		"human_key": ticket.HumanKey, "status": ticket.Status,
	}
	if ticket.AssignedTo != nil {
		payload["to_assignee"] = strconv.FormatInt(*ticket.AssignedTo, 10)
	}
	// Public reply only: internal notes have a narrower visibility boundary and
	// do not enter this notification path. Never publish the comment body here.
	s.emitTicketEvent(ticket, domainevent.DomainEvent{
		BizType: domainevent.BizTicket, Action: domainevent.TicketCommented,
		BizID: strconv.FormatInt(ticket.ID, 10), ActorID: actorUserID,
		Payload: payload, Timestamp: time.Now(),
	})
	return comment, nil
}

// CreateNote 创建内部备注（2a：创建人或处理人可写）
func (s *Service) CreateNote(ctx context.Context, req *model.CreateNoteRequest, actorUserID int64) (*model.TicketComment, error) {
	var result *model.TicketComment
	err := s.withHTTPCommand(ctx, "notes", actorUserID, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		result, err = s.createNoteCommand(ctx, tx, req, actorUserID)
		return err
	}, req.TicketID)
	return result, err
}

func (s *Service) createNoteCommand(ctx context.Context, tx pgx.Tx, req *model.CreateNoteRequest, actorUserID int64) (*model.TicketComment, error) {
	if err := s.authorizeCheck(ctx, actorUserID, "note", strconv.FormatInt(req.TicketID, 10)); err != nil {
		return nil, err
	}
	comment := &model.TicketComment{
		TicketID:   req.TicketID,
		UserID:     actorUserID,
		Content:    req.Content,
		IsInternal: true,
	}
	// HC1（A4）：内部备注与事件同事务（读写集合一致：能写 note 者必能见其事件流）
	ownTx := tx == nil
	if ownTx {
		var err error
		tx, err = s.db.Begin(ctx)
		if err != nil {
			return nil, fmt.Errorf("begin tx: %w", err)
		}
		defer tx.Rollback(ctx)
	}
	if err := s.requireTicketDefinition(ctx, req.TicketID); err != nil {
		return nil, err
	}
	if err := s.ticketRepo.CreateCommentTx(ctx, tx, comment); err != nil {
		return nil, err
	}
	if err := s.ticketRepo.CreateEventTx(ctx, tx, &model.TicketEvent{
		TicketID: req.TicketID, UserID: actorUserID, Action: EventNote,
	}); err != nil {
		return nil, err
	}
	if ownTx {
		if err := tx.Commit(ctx); err != nil {
			return nil, fmt.Errorf("commit tx: %w", err)
		}
	}
	return comment, nil
}

// ListComments 查询工单回复列表
func (s *Service) ListComments(ctx context.Context, ticketID, actorUserID int64) ([]*model.TicketComment, error) {
	if err := s.authorizeCheck(ctx, actorUserID, "read", strconv.FormatInt(ticketID, 10)); err != nil {
		return nil, err
	}
	// BK-1（2b Step 4 门禁）：内部备注仅 创建人/处理人/admin 可见，
	// 透明读旁观者只返回公开回复。note 动作的放行集合恰为该集合，直接复用判定：
	// errDenied（可见但非内部可见集合）→ 降级为仅公开；DB 错误上抛（Q3）。
	ok, err := s.authorize(ctx, actorUserID, "note", strconv.FormatInt(ticketID, 10))
	if err != nil {
		if errors.Is(err, errDenied) {
			return s.ticketRepo.ListComments(ctx, ticketID, false)
		}
		return nil, err
	}
	return s.ticketRepo.ListComments(ctx, ticketID, ok)
}
