package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
)

// --- 工单类型 ---

// GetTicketType 按 code 查询工单类型
func (r *TicketRepo) GetTicketType(ctx context.Context, code string) (*model.TicketType, error) {
	var t model.TicketType
	err := IAMDB(ctx, r.db).QueryRow(ctx, `
		SELECT id, code, name, COALESCE(description, ''), states, transitions,
			COALESCE(transition_meta, '{}'::jsonb), default_sla_hours, has_custom_fields, is_active, version, created_at, current_published_version, read_policy, read_role_codes
		FROM ticket_types WHERE code = $1`, code).Scan(
		&t.ID, &t.Code, &t.Name, &t.Description, &t.States, &t.Transitions, &t.TransitionMeta,
		&t.DefaultSLAHours, &t.HasCustomFields, &t.IsActive, &t.Version, &t.CreatedAt, &t.CurrentPublishedVersion, &t.ReadPolicy, &t.ReadRoleCodes,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errcode.ErrTicketTypeNotFound
		}
		return nil, fmt.Errorf("get ticket type: %w", err)
	}
	return &t, nil
}

// ListTicketTypes 查询全部启用工单类型
func (r *TicketRepo) ListTicketTypes(ctx context.Context) ([]*model.TicketType, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, code, name, COALESCE(description, ''), states, transitions,
			COALESCE(transition_meta, '{}'::jsonb), default_sla_hours, has_custom_fields, is_active, version, created_at, current_published_version, read_policy
		FROM ticket_types WHERE is_active = true ORDER BY id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list ticket types: %w", err)
	}
	defer rows.Close()
	types, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*model.TicketType, error) {
		var t model.TicketType
		if err := row.Scan(&t.ID, &t.Code, &t.Name, &t.Description, &t.States, &t.Transitions, &t.TransitionMeta,
			&t.DefaultSLAHours, &t.HasCustomFields, &t.IsActive, &t.Version, &t.CreatedAt, &t.CurrentPublishedVersion, &t.ReadPolicy); err != nil {
			return nil, err
		}
		return &t, nil
	})
	if err != nil {
		return nil, fmt.Errorf("collect ticket types: %w", err)
	}
	return types, nil
}

// ListTicketTypeFields 查询工单类型字段定义（池连接——仅限事务窗口外使用）。
func (r *TicketRepo) ListTicketTypeFields(ctx context.Context, typeCode string) ([]*model.TicketTypeField, error) {
	return listTicketTypeFields(ctx, r.db, typeCode)
}

// RowQuerier 流式读抽象（Query 多行）——pgx.Tx 与 *pgxpool.Pool 均满足。
// 用途=事务窗口内复用读方法（BK11：事务持连期间再向池取连=嵌套获取，N≥MaxConns 并发即自闭环
// 死锁——Create 修复 039aca6，Update 2026-10-27 随批：validate/apply 走 Tx 变体）。
type RowQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// ListTicketTypeFieldsTx 事务内读字段定义（Update 锁内 G2 校验/formula 重算用——与池版同列同序）。
func (r *TicketRepo) ListTicketTypeFieldsTx(ctx context.Context, q RowQuerier, typeCode string) ([]*model.TicketTypeField, error) {
	return listTicketTypeFields(ctx, q, typeCode)
}

func listTicketTypeFields(ctx context.Context, q RowQuerier, typeCode string, lock ...bool) ([]*model.TicketTypeField, error) {
	query := `
		SELECT id, type_code, field_key, field_label, field_type, field_options, field_meta, required, COALESCE(validate_regex, ''), sort_order,
        COALESCE((SELECT field_id FROM ticket_field_identities i WHERE i.type_code=ticket_type_fields.type_code AND i.field_key=ticket_type_fields.field_key AND i.retired_at IS NULL),0)
		FROM ticket_type_fields WHERE type_code = $1 ORDER BY sort_order ASC, id ASC`
	if len(lock) > 0 && lock[0] {
		query += ` FOR SHARE`
	}
	rows, err := q.Query(ctx, query, typeCode)
	if err != nil {
		return nil, fmt.Errorf("list ticket type fields: %w", err)
	}
	defer rows.Close()
	fields, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*model.TicketTypeField, error) {
		var f model.TicketTypeField
		if err := row.Scan(&f.ID, &f.TypeCode, &f.FieldKey, &f.FieldLabel, &f.FieldType, &f.FieldOptions, &f.FieldMeta, &f.Required, &f.ValidateRegex, &f.SortOrder, &f.FieldID); err != nil {
			return nil, err
		}
		return &f, nil
	})
	if err != nil {
		return nil, fmt.Errorf("collect ticket type fields: %w", err)
	}
	return fields, nil
}

// ===== IW3/BK-18：类型/字段/模板管理（写侧） =====

// CreateTicketType 新建工单类型（states/transitions 由 service 层给默认值或已校验 JSON）
func (r *TicketRepo) CreateTicketType(ctx context.Context, t *model.TicketType) error {
	// Lock the approved active roles as part of the inserting statement. Delete
	// holds the same rows FOR UPDATE before checking live policy references.
	const q = `WITH approved AS MATERIALIZED (
        SELECT code FROM roles WHERE code=ANY($9::text[]) AND status=1 AND deleted_at IS NULL ORDER BY id FOR SHARE
    ) INSERT INTO ticket_types (code,name,description,states,transitions,default_sla_hours,is_active,read_policy,read_role_codes)
    SELECT $1,$2,NULLIF($3,''),$4,$5,$6,$7,COALESCE(NULLIF($8,''),'participants_only'),COALESCE($9,'{}'::text[])
    WHERE (SELECT count(*) FROM approved)=COALESCE(cardinality($9),0)
    RETURNING id,created_at,version,read_policy,read_role_codes`
	err := IAMDB(ctx, r.db).QueryRow(ctx, q, t.Code, t.Name, t.Description, t.States, t.Transitions, t.DefaultSLAHours, t.IsActive, t.ReadPolicy, t.ReadRoleCodes).Scan(&t.ID, &t.CreatedAt, &t.Version, &t.ReadPolicy, &t.ReadRoleCodes)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errcode.New(errcode.ErrInvalidParams.Code, "指定角色须存在、启用且不重复")
		}
		if ec := mapUniqueViolation(err); ec != nil {
			return ec
		}
		return fmt.Errorf("create ticket type: %w", err)
	}
	return nil
}

// UpdateTicketType 更新类型（patch：COALESCE 保持；code 不可改）。
// 可选 targetID 与版本同时进入最终写谓词，避免同码重建后的跨对象覆盖。
// P1-3 乐观锁：version == nil → 不做 CAS（保持旧 patch 语义）；version != nil →
// 谓词 AND version = $7，命中才写，且恒有 SET version = version + 1。
// 0 行（ErrNoRows）再定性：类型不存在 → 90003；存在但 version 不匹配 → 409 冲突。
func (r *TicketRepo) UpdateTicketType(ctx context.Context, code string, name *string, description *string, states, transitions, transitionMeta json.RawMessage, isActive *bool, version *int, targetID ...int64) (*model.TicketType, error) {
	q := `
		UPDATE ticket_types SET
			name = COALESCE($2, name),
			description = COALESCE($3, description),
			states = COALESCE($4, states),
			transitions = COALESCE($5, transitions),
			transition_meta = COALESCE($6, transition_meta),
			is_active = COALESCE($7, is_active),
			version = version + 1
		WHERE code = $1`
	args := []any{code, name, description, states, transitions, transitionMeta, isActive}
	if version != nil {
		q += ` AND version = $8`
		args = append(args, *version)
	}
	if len(targetID) > 0 {
		q += fmt.Sprintf(" AND id = $%d", len(args)+1)
		args = append(args, targetID[0])
	}
	q += `
		RETURNING id, code, name, COALESCE(description, ''), states, transitions,
			COALESCE(transition_meta, '{}'::jsonb), default_sla_hours, has_custom_fields, is_active, version, created_at, current_published_version, read_policy, read_role_codes`
	var t model.TicketType
	err := IAMDB(ctx, r.db).QueryRow(ctx, q, args...).Scan(
		&t.ID, &t.Code, &t.Name, &t.Description, &t.States, &t.Transitions, &t.TransitionMeta,
		&t.DefaultSLAHours, &t.HasCustomFields, &t.IsActive, &t.Version, &t.CreatedAt, &t.CurrentPublishedVersion, &t.ReadPolicy, &t.ReadRoleCodes)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// 0 行 = 类型不存在 或 version 不匹配；给最精确的语义码。
			return nil, r.resolveTypeVersionMiss(ctx, code, version)
		}
		return nil, fmt.Errorf("update ticket type: %w", err)
	}
	return &t, nil
}

// resolveTypeVersionMiss 类型更新命中 0 行时的定性：
// 类型不存在 → 90003；存在但并发更新（version 漂移）→ 409。
func (r *TicketRepo) resolveTypeVersionMiss(ctx context.Context, code string, version *int) error {
	var exists bool
	if err := IAMDB(ctx, r.db).QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM ticket_types WHERE code = $1)`, code).Scan(&exists); err != nil {
		return fmt.Errorf("resolve ticket type existence: %w", err)
	}
	if !exists {
		return errcode.ErrTicketTypeNotFound
	}
	if version != nil {
		return errcode.ErrConcurrentModification
	}
	// 理论上不可达（无 CAS 时存在即命中）；保守返回冲突而非静默。
	return errcode.ErrConcurrentModification
}

// DeleteTicketType 删除类型（有工单/模板引用禁删；字段随类型一并删除）
func (r *TicketRepo) DeleteTicketType(ctx context.Context, code string, target ...ConfigTarget) error {
	tx, err := IAMDB(ctx, r.db).Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var id int64
	var version int
	if err := tx.QueryRow(ctx, `SELECT id, version FROM ticket_types WHERE code=$1 FOR UPDATE`, code).Scan(&id, &version); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errcode.ErrTicketTypeNotFound
		}
		return err
	}
	if len(target) > 0 && !target[0].matches(id, version) {
		return errcode.ErrConcurrentModification
	}
	var published bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM ticket_type_definitions WHERE type_code=$1)`, code).Scan(&published); err != nil {
		return err
	}
	if published {
		return errcode.ErrConflict
	}
	var cnt int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM tickets WHERE type_code = $1`, code).Scan(&cnt); err != nil {
		return fmt.Errorf("count tickets by type: %w", err)
	}
	if cnt > 0 {
		return errcode.ErrConflict // 有工单禁删，走停用
	}
	// 模板引用预检：ticket_templates.type_code FK 无级联，漏检则删除时 23503 裸 500
	// （与工单禁删同语义移为友好路径）
	var tplCnt int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM ticket_templates WHERE type_code = $1`, code).Scan(&tplCnt); err != nil {
		return fmt.Errorf("count templates by type: %w", err)
	}
	if tplCnt > 0 {
		return errcode.ErrConflict // 有模板引用禁删，先清理模板
	}
	if _, err := tx.Exec(ctx, `DELETE FROM ticket_type_fields WHERE type_code = $1`, code); err != nil {
		return fmt.Errorf("delete type fields: %w", err)
	}
	tag, err := tx.Exec(ctx, `DELETE FROM ticket_types WHERE code = $1`, code)
	if err != nil {
		return fmt.Errorf("delete ticket type: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errcode.ErrTicketTypeNotFound
	}
	return tx.Commit(ctx)
}

// dictFieldRef 新字段集中的字典引用（code 为锁目标；fieldKey 仅用于错误定位）。
type dictFieldRef struct {
	code     string
	fieldKey string
}

// dictFieldReferences 抽取新字段集中 select/radio/multi_select 规范的
// `dict:<code>` 引用（与 service.checkDictCodesExist 同一判定形态：单元素
// JSON 数组 + "dict:" 前缀字符串），按 code 去重并升序返回——稳定加锁序列，
// 防两个并发 replace 交叉取锁死锁。
func dictFieldReferences(fields []model.TicketTypeField) []dictFieldRef {
	seen := make(map[string]string, len(fields)) // code → 首个引用字段 key
	var refs []dictFieldRef
	for i := range fields {
		f := &fields[i]
		if f.FieldType != "select" && f.FieldType != "multi_select" && f.FieldType != "radio" {
			continue
		}
		var elems []json.RawMessage
		if json.Unmarshal(f.FieldOptions, &elems) != nil || len(elems) != 1 {
			continue // 非单元素字典引用形态（具体选项列表）不算引用
		}
		var sv string
		if json.Unmarshal(elems[0], &sv) != nil || !strings.HasPrefix(sv, "dict:") {
			continue
		}
		code := strings.TrimPrefix(sv, "dict:")
		if _, dup := seen[code]; !dup {
			seen[code] = f.FieldKey
			refs = append(refs, dictFieldRef{code: code, fieldKey: f.FieldKey})
		}
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].code < refs[j].code })
	return refs
}

// ReplaceTypeFields 全量替换类型字段集（事务内先清后插）+ has_custom_fields 同步。
// 可选 targetID 先与父类型 CAS 一起核验，失败时不清字段。
//
// P1-3 乐观锁决策：以「父类型 ticket_types.version」作为唯一 CAS 谓词（同一个事务内
// 先 UPDATE ticket_types SET version = version + 1 WHERE code = $1 [AND version = $n]，
// 0 行 → 409）。理由：字段集是类型配置的一部分，父类型版本是唯一权威；字段行在
// Replace 语义下每次整体清空重插，无自然单行版本语义，故 ticket_type_fields.version
// 列（迁移 000027 添加）在本方法中不作为并发谓词，仅保持三表结构一致。
// version == nil → 不做 CAS（保持旧行为），但仍递增父版本（使后续携版本的调用
// 能观测到本次修改）。
//
// B1-2 存量收口（2026-11-20 审计续批）：CAS 命中后按稳定排序为所有新规范引用取
// dict_types 父行 FOR KEY SHARE——与 DeleteTypeByCode 的 FOR UPDATE 互斥，锁内
// 确认存在并持有至提交：删除方锁后重扫必看到本事务写入的引用；字典在等锁期间
// 被删则本事务回滚（引用不落库）。
func (r *TicketRepo) ReplaceTypeFields(ctx context.Context, code string, fields []model.TicketTypeField, version *int, targetID ...int64) error {
	tx, err := IAMDB(ctx, r.db).Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := r.ReplaceTypeFieldsTx(ctx, tx, code, fields, version, targetID...); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ReplaceTypeFieldsTx joins an owning configuration transaction.
func (r *TicketRepo) ReplaceTypeFieldsTx(ctx context.Context, tx pgx.Tx, code string, fields []model.TicketTypeField, version *int, targetID ...int64) error {
	// 1. 父类型版本 CAS（先于任何字段写入，锁父行）
	casQ := `UPDATE ticket_types SET version = version + 1 WHERE code = $1`
	casArgs := []any{code}
	if version != nil {
		casQ += ` AND version = $2`
		casArgs = append(casArgs, *version)
	}
	if len(targetID) > 0 {
		casQ += fmt.Sprintf(" AND id = $%d", len(casArgs)+1)
		casArgs = append(casArgs, targetID[0])
	}
	tag, err := tx.Exec(ctx, casQ, casArgs...)
	if err != nil {
		return fmt.Errorf("bump ticket type version: %w", err)
	}
	if tag.RowsAffected() == 0 {
		// 0 行 = 类型不存在 或 version 不匹配；给最精确的语义码。
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM ticket_types WHERE code = $1)`, code).Scan(&exists); err != nil {
			return fmt.Errorf("resolve ticket type existence: %w", err)
		}
		if !exists {
			return errcode.ErrTicketTypeNotFound
		}
		return errcode.ErrConcurrentModification
	}

	// 1.5 字典父引用锁（稳定排序，锁内确认存在并持有至提交）
	for _, ref := range dictFieldReferences(fields) {
		var locked string
		if err := tx.QueryRow(ctx,
			`SELECT code FROM dict_types WHERE code = $1 FOR KEY SHARE`, ref.code).Scan(&locked); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errcode.New(errcode.ErrInvalidParams.Code,
					fmt.Sprintf("字段 %q 引用的字典 %q 不存在", ref.fieldKey, ref.code))
			}
			return fmt.Errorf("lock dict parent %s: %w", ref.code, err)
		}
	}

	keys := make([]string, 0, len(fields))
	for _, f := range fields {
		keys = append(keys, f.FieldKey)
	}
	if _, err := tx.Exec(ctx, `UPDATE ticket_field_identities SET retired_at=NOW() WHERE type_code=$1 AND retired_at IS NULL AND NOT(field_key=ANY($2::text[]))`, code, keys); err != nil {
		return err
	}
	for _, key := range keys {
		if _, err := tx.Exec(ctx, `INSERT INTO ticket_field_identities(type_code,field_key) VALUES($1,$2) ON CONFLICT(type_code,field_key) WHERE retired_at IS NULL DO NOTHING`, code, key); err != nil {
			return err
		}
	}
	// 2. 清空后整体重插字段集
	if _, err := tx.Exec(ctx, `DELETE FROM ticket_type_fields WHERE type_code = $1`, code); err != nil {
		return fmt.Errorf("clear type fields: %w", err)
	}
	for i := range fields {
		f := &fields[i]
		if _, err := tx.Exec(ctx, `
			INSERT INTO ticket_type_fields
				(type_code, field_key, field_label, field_type, field_options, field_meta, required, validate_regex, sort_order)
			VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), $9)`,
			code, f.FieldKey, f.FieldLabel, f.FieldType, f.FieldOptions, f.FieldMeta, f.Required, f.ValidateRegex, f.SortOrder); err != nil {
			return fmt.Errorf("insert type field %s: %w", f.FieldKey, err)
		}
	}
	if _, err := tx.Exec(ctx,
		`UPDATE ticket_types SET has_custom_fields = $2 WHERE code = $1`, code, len(fields) > 0); err != nil {
		return fmt.Errorf("sync has_custom_fields: %w", err)
	}
	return nil
}

// ListTicketTypeFieldsAll 管理端全量读取（与只读版同列，含 validate_regex）
func (r *TicketRepo) ListTicketTypeFieldsAll(ctx context.Context, typeCode string) ([]*model.TicketTypeField, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, type_code, field_key, field_label, field_type, field_options, field_meta, required, COALESCE(validate_regex, ''), sort_order,
        COALESCE((SELECT field_id FROM ticket_field_identities i WHERE i.type_code=ticket_type_fields.type_code AND i.field_key=ticket_type_fields.field_key AND i.retired_at IS NULL),0)
		FROM ticket_type_fields WHERE type_code = $1 ORDER BY sort_order ASC, id ASC`, typeCode)
	if err != nil {
		return nil, fmt.Errorf("list type fields: %w", err)
	}
	defer rows.Close()
	fields, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*model.TicketTypeField, error) {
		var f model.TicketTypeField
		if err := row.Scan(&f.ID, &f.TypeCode, &f.FieldKey, &f.FieldLabel, &f.FieldType, &f.FieldOptions, &f.FieldMeta, &f.Required, &f.ValidateRegex, &f.SortOrder, &f.FieldID); err != nil {
			return nil, err
		}
		return &f, nil
	})
	return fields, err
}

// ListTicketTypesAdmin 管理端全量（含停用）
func (r *TicketRepo) ListTicketTypesAdmin(ctx context.Context) ([]*model.TicketType, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, code, name, COALESCE(description, ''), states, transitions,
			COALESCE(transition_meta, '{}'::jsonb), default_sla_hours, has_custom_fields, is_active, version, created_at, current_published_version, read_policy, read_role_codes
		FROM ticket_types ORDER BY id ASC`)
	if err != nil {
		return nil, fmt.Errorf("list ticket types admin: %w", err)
	}
	defer rows.Close()
	types, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*model.TicketType, error) {
		var t model.TicketType
		if err := row.Scan(&t.ID, &t.Code, &t.Name, &t.Description, &t.States, &t.Transitions, &t.TransitionMeta,
			&t.DefaultSLAHours, &t.HasCustomFields, &t.IsActive, &t.Version, &t.CreatedAt, &t.CurrentPublishedVersion, &t.ReadPolicy, &t.ReadRoleCodes); err != nil {
			return nil, err
		}
		return &t, nil
	})
	return types, err
}

// ConfigTarget is additive to code-only deletion; missing conditions retain legacy behavior.
type ConfigTarget struct {
	ID      *int64
	Version *int
}

func (t ConfigTarget) matches(id int64, version int) bool {
	return (t.ID == nil || *t.ID == id) && (t.Version == nil || *t.Version == version)
}
