package ticket

import (
	"context"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
)

// --- 工单关联 ---

// CreateRelation 建立工单关联（对 target 走 L2/L3 鉴权）
func (s *Service) CreateRelation(ctx context.Context, req *model.CreateRelationRequest, actorUserID int64) (*model.TicketRelation, error) {
	if req.SourceTicketID == req.TargetTicketID {
		return nil, errcode.ErrInvalidParams
	}
	var result *model.TicketRelation
	err := s.withHTTPCommand(ctx, "relations", actorUserID, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		result, err = s.createRelationCommand(ctx, tx, req, actorUserID)
		return err
	})
	return result, err
}

func (s *Service) createRelationCommand(ctx context.Context, tx pgx.Tx, req *model.CreateRelationRequest, actorUserID int64) (*model.TicketRelation, error) {
	// W0b（二十四批侧信道）：鉴权先行——不可见工单不得经查重 409 泄露存在性，
	// 须先走 authorizeCheck 返回 404+90001（防枚举语义与 Get/Update 同型）。
	// 对 source 和 target 都做 update 鉴权（建立关联视为修改操作，需 update 权限）
	for _, idStr := range []string{strconv.FormatInt(req.SourceTicketID, 10), strconv.FormatInt(req.TargetTicketID, 10)} {
		if err := s.authorizeCheck(ctx, actorUserID, "update", idStr); err != nil {
			return nil, err
		}
	}
	// Authorize in source/target order before the stable two-row lock.
	// A source rejection must not depend on whether the target exists.
	if err := s.lockCommandTickets(ctx, tx, req.SourceTicketID, req.TargetTicketID); err != nil {
		return nil, err
	}
	for _, id := range []int64{req.SourceTicketID, req.TargetTicketID} {
		if err := s.requireTicketDefinition(ctx, id); err != nil {
			return nil, err
		}
	}
	// BK-5（A5）：反向判重——A→B 与 B→A 视为同一关联（DB 唯一索引仅防同向）；
	// 预检后移为友好路径，并发/顺序重复由 uq_ticket_relations_normalized
	//（000028）兜底 → repo 层 23505 映射 ErrConflict（409），语义不变
	relType := req.RelationType
	if relType == "" {
		relType = "related"
	}
	dup, err := s.ticketRepo.ExistsRelationBetweenTx(ctx, tx, req.SourceTicketID, req.TargetTicketID, relType)
	if err != nil {
		return nil, err
	}
	if dup {
		return nil, errcode.ErrConflict
	}
	rel := &model.TicketRelation{
		SourceTicketID: req.SourceTicketID,
		TargetTicketID: req.TargetTicketID,
		RelationType:   relType, // 回显规范化值（2026-10-14 契约审计 B2：空入参原样回显致创建响应 "" 与列表 "related" 漂移）
		CreatedBy:      actorUserID,
	}
	if err := s.ticketRepo.CreateRelationTx(ctx, tx, rel); err != nil {
		return nil, err
	}
	return rel, nil
}

// ListRelations 查询工单关联列表
func (s *Service) ListRelations(ctx context.Context, ticketID, actorUserID int64) ([]*model.TicketRelation, error) {
	if err := s.authorizeCheck(ctx, actorUserID, "read", strconv.FormatInt(ticketID, 10)); err != nil {
		return nil, err
	}
	filter, err := s.resolveListFilter(ctx, actorUserID)
	if err != nil {
		return nil, err
	}
	return s.ticketRepo.ListRelations(ctx, ticketID, filter)
}
