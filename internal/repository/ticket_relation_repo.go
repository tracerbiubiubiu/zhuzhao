package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/resource"
)

// --- 工单关联（2a 前移）---

// ExistsRelationBetween BK-5：双向判重——A→B 与 B→A 视为同一关联。
// 【P1-2 更新】并发唯一性现由迁移 000028 的「规范化对」部分唯一索引
// uq_ticket_relations_normalized(LEAST(src,tgt), GREATEST(src,tgt), relation_type)
// 兜底；本前置检查仅用于「顺序重复」的良好 UX（早返回 409），
// Tx 入口由 service 持双端票锁；旧仓储入口仍由唯一索引兜底并发。
func (r *TicketRepo) ExistsRelationBetween(ctx context.Context, source, target int64, relType string) (bool, error) {
	return r.existsRelationBetween(ctx, IAMDB(ctx, r.db), source, target, relType)
}

func (r *TicketRepo) ExistsRelationBetweenTx(ctx context.Context, tx pgx.Tx, source, target int64, relType string) (bool, error) {
	return r.existsRelationBetween(ctx, tx, source, target, relType)
}

func (r *TicketRepo) existsRelationBetween(ctx context.Context, q rowExec, source, target int64, relType string) (bool, error) {
	var exists bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM ticket_relations
			WHERE relation_type = $3 AND deleted_at IS NULL
			  AND ((source_ticket_id = $1 AND target_ticket_id = $2)
			    OR (source_ticket_id = $2 AND target_ticket_id = $1))
		)`, source, target, relType).Scan(&exists)
	return exists, err
}

// CreateRelation 建立工单关联
func (r *TicketRepo) CreateRelation(ctx context.Context, rel *model.TicketRelation) error {
	return r.createRelation(ctx, IAMDB(ctx, r.db), rel)
}

func (r *TicketRepo) CreateRelationTx(ctx context.Context, tx pgx.Tx, rel *model.TicketRelation) error {
	return r.createRelation(ctx, tx, rel)
}

func (r *TicketRepo) createRelation(ctx context.Context, q rowExec, rel *model.TicketRelation) error {
	relType := rel.RelationType
	if relType == "" {
		relType = "related"
	}
	err := q.QueryRow(ctx, `
		INSERT INTO ticket_relations (source_ticket_id, target_ticket_id, relation_type, created_by)
		VALUES ($1, $2, $3, $4) RETURNING id, created_at`,
		rel.SourceTicketID, rel.TargetTicketID, relType, rel.CreatedBy,
	).Scan(&rel.ID, &rel.CreatedAt)
	if err != nil {
		// 23505：并发/顺序重复关联（uq_ticket_relations_normalized 规范化对唯一索引，
		// 迁移 000028）→ mapUniqueViolation 默认映射 errcode.ErrConflict（409），
		// 与 service 层预检的 ErrConflict 语义一致。
		if ec := mapUniqueViolation(err); ec != nil {
			return ec
		}
		if ec := MapForeignKeyViolation(err); ec != nil {
			return ec // 并发删关联工单（23503）→ 400，非 500
		}
		return fmt.Errorf("create relation: %w", err)
	}
	return nil
}

// ListRelations 查询已获权当前工单的直接关联，两边的对端均使用工单读范围。
func (r *TicketRepo) ListRelations(ctx context.Context, ticketID int64, filter resource.Filter) ([]*model.TicketRelation, error) {
	if filter.Where == "" && !filter.Unscoped {
		return nil, fmt.Errorf("list relations: missing peer ticket scope filter")
	}
	args := append(append([]interface{}{}, filter.Args...), ticketID)
	ticket := fmt.Sprintf("$%d", len(args))
	query := `
		SELECT id, source_ticket_id, target_ticket_id, relation_type, created_by, created_at
		FROM ticket_relations rel
		WHERE deleted_at IS NULL AND (source_ticket_id = ` + ticket + ` OR target_ticket_id = ` + ticket + ")"
	if filter.Where != "" {
		query += ` AND EXISTS (SELECT 1 FROM tickets WHERE id =
			CASE WHEN rel.source_ticket_id = ` + ticket + ` THEN rel.target_ticket_id ELSE rel.source_ticket_id END
			AND (` + filter.Where + `))`
	}
	rows, err := r.db.Query(ctx, query+" ORDER BY created_at ASC", args...)
	if err != nil {
		return nil, fmt.Errorf("list relations: %w", err)
	}
	defer rows.Close()
	relations, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*model.TicketRelation, error) {
		var rel model.TicketRelation
		if err := row.Scan(&rel.ID, &rel.SourceTicketID, &rel.TargetTicketID, &rel.RelationType, &rel.CreatedBy, &rel.CreatedAt); err != nil {
			return nil, err
		}
		return &rel, nil
	})
	if err != nil {
		return nil, fmt.Errorf("collect relations: %w", err)
	}
	return relations, nil
}
