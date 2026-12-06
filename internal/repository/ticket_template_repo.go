package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
)

// --- 工单模板（2a 前移）---

// GetTicketTemplate 按 code 查询工单模板
func (r *TicketRepo) GetTicketTemplate(ctx context.Context, code string) (*model.TicketTemplate, error) {
	var t model.TicketTemplate
	err := r.db.QueryRow(ctx, `
		SELECT id, code, name, type_code, default_priority, default_fields, default_sla_minutes,
			version, org_id, org_path::text, created_by, created_at, updated_at
		FROM ticket_templates WHERE code = $1 AND deleted_at IS NULL`, code).Scan(
		&t.ID, &t.Code, &t.Name, &t.TypeCode, &t.DefaultPriority, &t.DefaultFields, &t.DefaultSLAMinutes, &t.Version,
		&t.OrgID, &t.OrgPath, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errcode.ErrNotFound
		}
		return nil, fmt.Errorf("get ticket template: %w", err)
	}
	return &t, nil
}

// ListTicketTemplates 查询工单模板列表
func (r *TicketRepo) ListTicketTemplates(ctx context.Context) ([]*model.TicketTemplate, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, code, name, type_code, default_priority, default_fields, default_sla_minutes,
			version, org_id, org_path::text, created_by, created_at, updated_at
		FROM ticket_templates WHERE deleted_at IS NULL ORDER BY id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list ticket templates: %w", err)
	}
	defer rows.Close()
	templates, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*model.TicketTemplate, error) {
		var t model.TicketTemplate
		if err := row.Scan(&t.ID, &t.Code, &t.Name, &t.TypeCode, &t.DefaultPriority, &t.DefaultFields, &t.DefaultSLAMinutes, &t.Version,
			&t.OrgID, &t.OrgPath, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		return &t, nil
	})
	if err != nil {
		return nil, fmt.Errorf("collect ticket templates: %w", err)
	}
	return templates, nil
}

// CreateTicketTemplate 新建模模板（org_path 由 service 层解析后传入）
func (r *TicketRepo) CreateTicketTemplate(ctx context.Context, t *model.TicketTemplate) error {
	const q = `
		INSERT INTO ticket_templates
			(code, name, type_code, default_priority, default_fields, default_sla_minutes, org_id, org_path, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8::ltree, $9)
		RETURNING id, created_at, updated_at`
	err := IAMDB(ctx, r.db).QueryRow(ctx, q,
		t.Code, t.Name, t.TypeCode, t.DefaultPriority, t.DefaultFields, t.DefaultSLAMinutes,
		t.OrgID, t.OrgPath, t.CreatedBy,
	).Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		if ec := mapUniqueViolation(err); ec != nil {
			return ec
		}
		return fmt.Errorf("create ticket template: %w", err)
	}
	return nil
}

// UpdateTicketTemplate 更新模板（patch：COALESCE 保持；code/type_code/org 不可改）。
// 可选 targetID 与版本同时进入最终写谓词。
// P1-3 乐观锁：version == nil → 不做 CAS（保持旧 patch 语义）；version != nil →
// 谓词 AND version = $6，命中才写，且恒有 SET version = version + 1。
// 0 行（ErrNoRows）再定性：模板不存在/已软删 → 404；存在但 version 不匹配 → 409 冲突。
func (r *TicketRepo) UpdateTicketTemplate(ctx context.Context, code string, name *string, defaultPriority *int, defaultFields json.RawMessage, defaultSLAMinutes *int, version *int, targetID ...int64) (*model.TicketTemplate, error) {
	q := `
		UPDATE ticket_templates SET
			name = COALESCE($2, name),
			default_priority = COALESCE($3, default_priority),
			default_fields = COALESCE($4, default_fields),
			default_sla_minutes = COALESCE($5, default_sla_minutes),
			version = version + 1,
			updated_at = NOW()
		WHERE code = $1 AND deleted_at IS NULL`
	args := []any{code, name, defaultPriority, defaultFields, defaultSLAMinutes}
	if version != nil {
		q += ` AND version = $6`
		args = append(args, *version)
	}
	if len(targetID) > 0 {
		q += fmt.Sprintf(" AND id = $%d", len(args)+1)
		args = append(args, targetID[0])
	}
	q += `
		RETURNING id, code, name, type_code, default_priority, default_fields, default_sla_minutes,
			version, org_id, org_path::text, created_by, created_at, updated_at`
	var t model.TicketTemplate
	err := IAMDB(ctx, r.db).QueryRow(ctx, q, args...).Scan(
		&t.ID, &t.Code, &t.Name, &t.TypeCode, &t.DefaultPriority, &t.DefaultFields, &t.DefaultSLAMinutes, &t.Version,
		&t.OrgID, &t.OrgPath, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, r.resolveTemplateVersionMiss(ctx, code, version)
		}
		return nil, fmt.Errorf("update ticket template: %w", err)
	}
	return &t, nil
}

// resolveTemplateVersionMiss 模板更新命中 0 行时的定性：
// 模板不存在/已软删 → 404；存在但并发更新（version 漂移）→ 409。
func (r *TicketRepo) resolveTemplateVersionMiss(ctx context.Context, code string, version *int) error {
	var exists bool
	if err := IAMDB(ctx, r.db).QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM ticket_templates WHERE code = $1 AND deleted_at IS NULL)`, code).Scan(&exists); err != nil {
		return fmt.Errorf("resolve ticket template existence: %w", err)
	}
	if !exists {
		return errcode.ErrNotFound
	}
	if version != nil {
		return errcode.ErrConcurrentModification
	}
	return errcode.ErrConcurrentModification
}

// DeleteTicketTemplate 物理删除模板（无引用方）
func (r *TicketRepo) DeleteTicketTemplate(ctx context.Context, code string, target ...ConfigTarget) error {
	q := `DELETE FROM ticket_templates WHERE code = $1`
	args := []any{code}
	if len(target) > 0 {
		if target[0].ID != nil {
			q += fmt.Sprintf(" AND id=$%d", len(args)+1)
			args = append(args, *target[0].ID)
		}
		if target[0].Version != nil {
			q += fmt.Sprintf(" AND version=$%d", len(args)+1)
			args = append(args, *target[0].Version)
		}
	}
	tag, err := IAMDB(ctx, r.db).Exec(ctx, q, args...)
	if err != nil {
		return fmt.Errorf("delete ticket template: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return r.resolveTemplateVersionMiss(ctx, code, nil)
	}
	return nil
}
