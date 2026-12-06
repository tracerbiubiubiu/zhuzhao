package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	commentref "github.com/tracerbiubiubiu/zhuzhao/internal/model/comment"
)

// --- 评论 / 备注 ---

// CreateComment 创建工单回复/备注（薄封装；HC1：service 层走事务版 + 评论事件）
func (r *TicketRepo) CreateComment(ctx context.Context, c *model.TicketComment) error {
	return r.CreateCommentTx(ctx, r.db, c)
}

// CreateCommentTx 事务内创建工单回复/备注
func (r *TicketRepo) CreateCommentTx(ctx context.Context, exec rowExec, c *model.TicketComment) error {
	const q = `INSERT INTO ticket_comments (ticket_id, user_id, content, is_internal) VALUES ($1, $2, $3, $4) RETURNING id, created_at`
	err := exec.QueryRow(ctx, q, c.TicketID, c.UserID, c.Content, c.IsInternal).Scan(&c.ID, &c.CreatedAt)
	if err != nil {
		return fmt.Errorf("create comment: %w", err)
	}
	return nil
}

// ListComments 查询工单回复列表。
// includeInternal=false 时过滤内部备注（BK-1：透明读旁观者仅见公开回复）。
func (r *TicketRepo) ListComments(ctx context.Context, ticketID int64, includeInternal bool) ([]*model.TicketComment, error) {
	where := "WHERE ticket_id = $1"
	if !includeInternal {
		where += " AND is_internal = false"
	}
	rows, err := r.db.Query(ctx, `
		SELECT id, ticket_id, user_id, content, is_internal, created_at
		FROM ticket_comments `+where+` ORDER BY created_at ASC`, ticketID)
	if err != nil {
		return nil, fmt.Errorf("list comments: %w", err)
	}
	defer rows.Close()
	comments, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*model.TicketComment, error) {
		var c model.TicketComment
		if err := row.Scan(&c.ID, &c.TicketID, &c.UserID, &c.Content, &c.IsInternal, &c.CreatedAt); err != nil {
			return nil, err
		}
		return &c, nil
	})
	if err != nil {
		return nil, fmt.Errorf("collect comments: %w", err)
	}
	// 作者回填（2026-10-13 展示统一批；此前 CreatedBy 裸 ID）——与工单 enrich 同款
	// 批量反查；失败不阻断（调用方降级显 ID）
	ids := make([]int64, 0, len(comments))
	seen := make(map[int64]struct{}, len(comments))
	for _, c := range comments {
		if c.UserID != 0 {
			if _, ok := seen[c.UserID]; !ok {
				seen[c.UserID] = struct{}{}
				ids = append(ids, c.UserID)
			}
		}
	}
	refs := userRefsByIDs(ctx, r.db, ids)
	for _, c := range comments {
		if ref, ok := refs[c.UserID]; ok {
			c.CreatedByName = ref.Name
			c.CreatedByNo = ref.No
		}
		// 可核证据版本仅公开评论回填（内部备注非可核对象，恒空——合同见
		// internal/model/comment；复测人用 GET 评论返回值原样引用）
		if !c.IsInternal {
			c.EvidenceVersion = commentref.EvidenceVersionToken(c.CreatedAt, c.Content)
		}
	}
	return comments, nil
}
