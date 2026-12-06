package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	commentref "github.com/tracerbiubiubiu/zhuzhao/internal/model/comment"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/reqid"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/resource"
)

// A dispatch group identifies the ticket even after the group and its links
// end. Project at the query boundary so keyword matches and write responses
// also use the same ordinary-ticket summary.
const riskRemediationTicketSQL = `EXISTS (SELECT 1 FROM risk_dispatch_groups g WHERE g.ticket_id = tickets.id)`

const riskRemediationTitleLiteral = `'` + model.RiskRemediationTicketTitle + `'`
const riskRemediationDescriptionLiteral = `'` + model.RiskRemediationTicketDescription + `'`

// TicketSummaryTitleSQL is the ordinary title expression for queries on tickets.
const TicketSummaryTitleSQL = `(CASE WHEN ` + riskRemediationTicketSQL +
	` THEN ` + riskRemediationTitleLiteral + ` ELSE tickets.title END)`

const ticketSelectColumns = `
	id, type_code, ` + TicketSummaryTitleSQL + ` AS title,
	CASE WHEN ` + riskRemediationTicketSQL + ` THEN ` + riskRemediationDescriptionLiteral + `
	ELSE COALESCE(description, '') END AS description, priority, status,
	created_by, assigned_to, org_id, org_path::text, custom_data, sla_due_at,
	status_changed_at, escalation_supervisor_id, created_at, updated_at,
	COALESCE(human_key, '') AS human_key, definition_version, revision, withdrawal_eligible`

// TicketRepo 工单数据访问
type TicketRepo struct {
	db *pgxpool.Pool
}

// NewTicketRepo 创建 TicketRepo
func NewTicketRepo(db *pgxpool.Pool) *TicketRepo {
	return &TicketRepo{db: db}
}

// Create 创建工单（事务内写 org_path + ticket_events）
func (r *TicketRepo) Create(ctx context.Context, t *model.Ticket) error {
	return r.CreateTx(ctx, r.db, t)
}

// CreateTx 事务内创建工单
func (r *TicketRepo) CreateTx(ctx context.Context, exec rowExec, t *model.Ticket) error {
	const q = `
		INSERT INTO tickets (type_code, title, description, priority, status, created_by, assigned_to, org_id, org_path, custom_data, status_changed_at, escalation_supervisor_id, definition_version, withdrawal_eligible)
		VALUES ($1, $2, NULLIF($3, ''), $4, $5, $6, $7, $8, $9::ltree, $10, NOW(), $11, $12, $13)
		RETURNING id, created_at, updated_at, status_changed_at, revision`
	err := exec.QueryRow(ctx, q,
		t.TypeCode, t.Title, t.Description, t.Priority, t.Status,
		t.CreatedBy, t.AssignedTo, t.OrgID, t.OrgPath, t.CustomData, t.EscalationSupervisor, t.DefinitionVersion, t.WithdrawalEligible,
	).Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt, &t.StatusChangedAt, &t.Revision)
	if err != nil {
		if ec := mapUniqueViolation(err); ec != nil {
			return ec
		}
		if ec := MapForeignKeyViolation(err); ec != nil {
			return ec // 并发删类型/组织（23503）→ 400，非 500
		}
		return fmt.Errorf("create ticket: %w", err)
	}
	return nil
}

// GetByID 按 ID 查询工单
func (r *TicketRepo) GetByID(ctx context.Context, id int64) (*model.Ticket, error) {
	const q = `SELECT` + ticketSelectColumns + ` FROM tickets WHERE id = $1`
	ticket, err := r.queryOne(ctx, q, id)
	if err != nil {
		return nil, err
	}
	enrichUserNames(ctx, IAMDB(ctx, r.db), []*model.Ticket{ticket})
	return ticket, nil
}

// GetVisibleByID applies the caller's complete row predicate before materializing a ticket.
func (r *TicketRepo) GetVisibleByID(ctx context.Context, id int64, filter resource.Filter) (*model.Ticket, error) {
	if filter.Where == "" && !filter.Unscoped {
		return nil, fmt.Errorf("ticket detail: missing scope filter")
	}
	args := append(append([]any{}, filter.Args...), id)
	where := fmt.Sprintf("tickets.id=$%d", len(args))
	if filter.Where != "" {
		where += " AND (" + filter.Where + ")"
	}
	ticket, err := r.queryOne(ctx, `SELECT`+ticketSelectColumns+` FROM tickets WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	enrichUserNames(ctx, IAMDB(ctx, r.db), []*model.Ticket{ticket})
	return ticket, nil
}

// GetVisibleAuthorization reads only the current policy and L3 facts, from the
// same snapshot as the L2 filter. Display data and names are unnecessary here.
func (r *TicketRepo) GetVisibleAuthorization(ctx context.Context, id int64, filter resource.Filter) (*model.Ticket, string, error) {
	if filter.Where == "" {
		return nil, "", fmt.Errorf("ticket authorization: missing scope filter")
	}
	args := append(append([]any{}, filter.Args...), id)
	query := fmt.Sprintf(`SELECT tickets.created_by,tickets.assigned_to,tickets.org_id,tickets.org_path::text, policy.read_policy
        FROM tickets JOIN ticket_types policy ON policy.code=tickets.type_code
        WHERE tickets.id=$%d AND (%s)`, len(args), filter.Where)
	var t model.Ticket
	var policy string
	err := IAMDB(ctx, r.db).QueryRow(ctx, query, args...).Scan(&t.CreatedBy, &t.AssignedTo, &t.OrgID, &t.OrgPath, &policy)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", errcode.ErrTicketNotFound
	}
	if err != nil {
		return nil, "", err
	}
	return &t, policy, nil
}

// GetByIDForUpdateTx 在评论写事务内锁定工单并取一致快照，锁持有至提交。
// 不限制状态：公开评论沿用允许回复已关闭工单的合同。不从池中取第二个连接。
func (r *TicketRepo) GetByIDForUpdateTx(ctx context.Context, exec rowExec, id int64) (*model.Ticket, error) {
	ticket, err := scanTicketRow(exec.QueryRow(ctx,
		`SELECT`+ticketSelectColumns+` FROM tickets WHERE id = $1 FOR UPDATE`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errcode.ErrTicketNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("lock ticket snapshot: %w", err)
	}
	return ticket, nil
}

// EnrichSnapshotUserNamesTx 复用写连接，按快照用户 ID 回填展示字段。
func (r *TicketRepo) EnrichSnapshotUserNamesTx(ctx context.Context, tx pgx.Tx, ticket *model.Ticket) {
	enrichUserNames(ctx, tx, []*model.Ticket{ticket})
}

// List 分页查询工单列表（拼接 GetFilter 行级过滤）
func (r *TicketRepo) List(ctx context.Context, filter resource.Filter, q model.TicketListQuery) ([]*model.Ticket, int64, error) {
	// IW4 fail-closed 哨兵：无谓词且未显式豁免 = 漏接 L2 scope 过滤，拒绝而非静默全量。
	// 全局管理员显式 Unscoped。普通 all-scope 仍须执行类型策略。
	if filter.Where == "" && !filter.Unscoped {
		return nil, 0, fmt.Errorf("ticket list: missing scope filter (obtain via registry.GetFilter, or set resource.Filter.Unscoped explicitly)")
	}
	page, pageSize := NormalizePage(q.Page, q.PageSize)

	// 拼接 WHERE：scope filter + 业务筛选——BK-21 同源件（S10 B10-5）：
	// buildTicketWhere 为 List/Export 两路共用（代码级同一构造函数，可见性不漂移）
	where, args := buildTicketWhere(filter, q)

	// count
	var total int64
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM tickets`+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count tickets: %w", err)
	}

	// list
	listArgs := append(append([]any{}, args...), pageSize, (page-1)*pageSize)
	listSQL := `SELECT` + ticketSelectColumns + ` FROM tickets` + where +
		` ORDER BY id DESC LIMIT $` + fmt.Sprint(len(args)+1) + ` OFFSET $` + fmt.Sprint(len(args)+2)
	rows, err := r.db.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list tickets: %w", err)
	}
	defer rows.Close()
	tickets, err := pgx.CollectRows(rows, scanTicketCollectableRow)
	if err != nil {
		return nil, 0, fmt.Errorf("collect tickets: %w", err)
	}
	enrichUserNames(ctx, r.db, tickets)
	return tickets, total, nil
}

// buildTicketWhere List/Export 共用的 WHERE 构造（BK-21：导出与列表代码级同源，
// cc 特例支/三轴自动一致——验收断言「导出行数 = 同筛选列表 total」锚定本同源性）。
func buildTicketWhere(filter resource.Filter, q model.TicketListQuery) (string, []any) {
	var conds []string
	var args []any
	if filter.Where != "" {
		args = append(args, filter.Args...)
		conds = append(conds, filter.Where)
	}
	// argOffset：scope filter（$1..$n）已占用的占位符数——业务条件必须从 n+1 起编，
	// 否则与 scope 占位符冲突 → PG 绑定错误 → 非 admin 任意筛选 500（2026-10-12 多账号
	// 实测发现：viewer/operator 列表筛选与工作台统计卡全 500，admin Unscoped 不受影响）
	bizConds, bizArgs := ticketListConds(q, len(args))
	conds = append(conds, bizConds...)
	args = append(args, bizArgs...)
	if len(conds) == 0 {
		return "", args
	}
	return " WHERE " + joinConds(conds), args
}

// CountByFilter 导出行数（钳制判定 + BK-21 行数一致断言数据源）——与 List 同 buildTicketWhere。
func (r *TicketRepo) CountByFilter(ctx context.Context, filter resource.Filter, q model.TicketListQuery) (int64, error) {
	if filter.Where == "" && !filter.Unscoped {
		return 0, fmt.Errorf("ticket count: missing scope filter (IW4 fail-closed 哨兵)")
	}
	where, args := buildTicketWhere(filter, q)
	var total int64
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM tickets`+where, args...).Scan(&total); err != nil {
		return 0, fmt.Errorf("count tickets: %w", err)
	}
	return total, nil
}

// StreamRowsByFilter 导出取行：无分页逐行回调，service出口校验实际行数并可提前返回错误。
// 工作表由handler增量编码，完成后显式Flush收尾。
func (r *TicketRepo) StreamRowsByFilter(ctx context.Context, filter resource.Filter, q model.TicketListQuery, fn func(*model.Ticket) error) error {
	if filter.Where == "" && !filter.Unscoped {
		return fmt.Errorf("ticket export: missing scope filter (IW4 fail-closed 哨兵)")
	}
	where, args := buildTicketWhere(filter, q)
	rows, err := r.db.Query(ctx,
		`SELECT`+ticketSelectColumns+` FROM tickets`+where+` ORDER BY id DESC`, args...)
	if err != nil {
		return fmt.Errorf("export tickets: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		t, err := scanTicketCollectableRow(rows)
		if err != nil {
			return fmt.Errorf("collect export row: %w", err)
		}
		if err := fn(t); err != nil {
			return err
		}
	}
	return rows.Err()
}

// ticketListConds 业务筛选条件拼装（scope 之外）：argOffset = scope filter 已占用的
// 占位符数，$n 从 offset+1 起编与合并后 args 严格同序（零 DB 纯函数测覆盖 offset 0/非 0）
func ticketListConds(q model.TicketListQuery, argOffset int) ([]string, []any) {
	var conds []string
	var args []any
	n := argOffset
	next := func(v any) string {
		args = append(args, v)
		n++
		return fmt.Sprintf("$%d", n)
	}
	if q.TypeCode != "" {
		conds = append(conds, "type_code = "+next(q.TypeCode))
	}
	if q.Status != "" {
		conds = append(conds, "status = "+next(q.Status))
	}
	if len(q.Statuses) > 0 {
		conds = append(conds, "status = ANY("+next(q.Statuses)+"::text[])")
	}
	if len(q.ExcludeStatuses) > 0 {
		conds = append(conds, "NOT (status = ANY("+next(q.ExcludeStatuses)+"::text[]))")
	}
	if q.Priority != nil {
		conds = append(conds, "priority = "+next(*q.Priority))
	}
	if q.AssigneeID != nil {
		conds = append(conds, "assigned_to = "+next(*q.AssigneeID))
	}
	if q.CreatedBy != nil {
		conds = append(conds, "created_by = "+next(*q.CreatedBy))
	}
	// 标题关键字：ILIKE 子串（D2-21 转义 + ESCAPE）；纯数字追加 ID 精确匹配——
	//「粘工单号」是运维高频动作，纯标题子串永远漏命中
	if q.Keyword != "" {
		kw := next("%" + escapeLike(q.Keyword) + "%")
		titleMatch := TicketSummaryTitleSQL + " ILIKE " + kw + ` ESCAPE '\'`
		if id, err := strconv.ParseInt(q.Keyword, 10, 64); err == nil {
			conds = append(conds, "("+titleMatch+" OR id = "+next(id)+")")
		} else {
			conds = append(conds, titleMatch)
		}
	}
	// 标签筛选（S10 B10-2）：可见性由外层 GetFilter 管线约束——标签不旁路 L2
	if q.Tag != "" {
		conds = append(conds, "EXISTS (SELECT 1 FROM tags tg WHERE tg.entity_type = 'ticket' AND tg.entity_id = tickets.id AND tg.tag = "+next(q.Tag)+")")
	}
	// 创建时间闭开区间（handler 已把 date 解析为 UTC 边界，to=次日 00:00）
	if q.CreatedFromAt != nil {
		conds = append(conds, "created_at >= "+next(*q.CreatedFromAt))
	}
	if q.CreatedToAt != nil {
		conds = append(conds, "created_at < "+next(*q.CreatedToAt))
	}
	return conds, args
}

// userRef 用户展示引用（2026-10-13 结构化消歧）：Name=real_name 优先空回退 username；
// No=工号独立字段（重名消歧器，前端 UserNameText 渲染「人名(工号)」三态降级）
type userRef struct {
	Name string
	No   string
}

type userRefQueryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

// userRefsByIDs 批量反查用户展示引用（单次 ANY 集查询；软删用户不回填——
// 调用方按缺失降级显 ID）。回填是读侧增强：失败返回空 map 不阻断主查询。
func userRefsByIDs(ctx context.Context, q userRefQueryer, ids []int64) map[int64]userRef {
	refs := make(map[int64]userRef, len(ids))
	if len(ids) == 0 {
		return refs
	}
	rows, err := q.Query(ctx,
		`SELECT id, COALESCE(NULLIF(real_name, ''), username), COALESCE(employee_no, '') FROM users WHERE id = ANY($1) AND deleted_at IS NULL`,
		ids)
	if err != nil {
		return refs
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var ref userRef
		if err := rows.Scan(&id, &ref.Name, &ref.No); err != nil {
			return refs
		}
		refs[id] = ref
	}
	if err := rows.Err(); err != nil {
		return refs
	}
	return refs
}

// enrichUserNames 批量回填创建人/处理人姓名（W4 随批件，03 S9：列表「处理人」列
// 裸 ID/N+1 消除；2026-10-13 升级结构化：name+employee_no 独立字段）。
func enrichUserNames(ctx context.Context, q userRefQueryer, tickets []*model.Ticket) {
	if len(tickets) == 0 {
		return
	}
	ids := make([]int64, 0, len(tickets)*2)
	seen := make(map[int64]struct{}, len(tickets)*2)
	add := func(id int64) {
		if id == 0 {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	for _, t := range tickets {
		add(t.CreatedBy)
		if t.AssignedTo != nil {
			add(*t.AssignedTo)
		}
	}
	if len(ids) == 0 {
		return
	}
	refs := userRefsByIDs(ctx, q, ids)
	for _, t := range tickets {
		if ref, ok := refs[t.CreatedBy]; ok {
			t.CreatedByName = ref.Name
			t.CreatedByNo = ref.No
		}
		if t.AssignedTo != nil {
			// 2026-10-14 契约审计 B3：随四字段统一值类型，回填不再取址
			if ref, ok := refs[*t.AssignedTo]; ok {
				t.AssigneeName = ref.Name
				t.AssigneeNo = ref.No
			}
		}
	}
}

// Update 全量更新工单标题/描述/优先级（非事务入口；全字段非 nil = 整行覆盖语义保留）
func (r *TicketRepo) Update(ctx context.Context, t *model.Ticket) error {
	updated, err := r.UpdateTx(ctx, r.db, t.ID, &t.Title, &t.Description, &t.Priority, nil)
	t.UpdatedAt = time.Time{}
	if updated != nil {
		t.UpdatedAt = updated.UpdatedAt
	}
	return err
}

// FieldImpact 每字段在途使用计数（B1-5 随行件——全量替换前的变更代价提示）。
// 状态口径与正式配置的在途守卫一致；使用 = custom_data 含该键。
func (r *TicketRepo) FieldImpact(ctx context.Context, typeCode string) (map[string]int, error) {
	rows, err := r.db.Query(ctx, `
		SELECT f.field_key, COUNT(t.id)
		FROM ticket_type_fields f
		LEFT JOIN tickets t
			ON t.type_code = f.type_code
			AND t.status <> ALL($2::text[])
			AND t.custom_data ? f.field_key
		WHERE f.type_code = $1
		GROUP BY f.field_key`, typeCode, ticketTerminalStatuses)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var key string
		var n int
		if err := rows.Scan(&key, &n); err != nil {
			return nil, err
		}
		out[key] = n
	}
	return out, rows.Err()
}

// LockCustomDataTx 行锁内读 custom_data 新鲜基线（分批审计 F-B1 修复 2026-10-21）：
// custom_data patch 此前基于事务外 GetByID 的基线在 Go 层合并后整列写回——两个并发
// Update 各持过期基线合并，后写者丢前写者键。本方法在更新事务内 FOR UPDATE 取基线
// （锁持至提交，同单更新串行化），合并与 G2 校验仍先行于写。0 行=已关闭（并发 close，
// BK-3 同款定性）→ ErrTicketAlreadyClosed。
func (r *TicketRepo) LockCustomDataTx(ctx context.Context, exec rowExec, ticketID int64) ([]byte, error) {
	var cd []byte
	err := exec.QueryRow(ctx,
		`SELECT custom_data FROM tickets WHERE id=$1 AND status NOT IN ('closed','cancelled') FOR UPDATE`, ticketID).Scan(&cd)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errcode.ErrTicketAlreadyClosed
	}
	if err != nil {
		return nil, fmt.Errorf("lock ticket custom_data: %w", err)
	}
	return cd, nil
}

// UpdateTx 事务内字段级更新工单（BK-3：WHERE status<>'closed' 条件更新——
// 消除「读后写」TOCTOU，并发 close 后本更新命中 0 行 → 90004；
// W4 十六批 Med：COALESCE 字段级更新——nil 字段不落 SET 覆盖，
// 两个并发 Update 各改不同字段不再互相冲掉。
// B5-4：+customData（nil 不覆盖；合并后的完整 JSONB——合并与 G2 重校验在 service 层）
// RETURNING 使用与读取同源的列和扫描器，结果为本次写后的整行，包含等待锁期间
// 其他已提交写入保留下来的字段；提交后不得用预读值或重新查票替代该版本。
func (r *TicketRepo) UpdateTx(ctx context.Context, exec rowExec, id int64, title, description *string, priority *int, customData []byte) (*model.Ticket, error) {
	const q = `
		UPDATE tickets SET
			title = CASE WHEN $2::text IS NOT NULL AND ` + riskRemediationTicketSQL + `
			             THEN ` + riskRemediationTitleLiteral + ` ELSE COALESCE($2, title) END,
			description = CASE WHEN $3::text IS NOT NULL AND ` + riskRemediationTicketSQL + `
			                   THEN ` + riskRemediationDescriptionLiteral + ` ELSE COALESCE($3, description) END,
			priority = COALESCE($4, priority),
			custom_data = COALESCE($5::jsonb, custom_data),
			updated_at = NOW()
		WHERE id = $1 AND status NOT IN ('closed','cancelled')
		RETURNING` + ticketSelectColumns
	ticket, err := scanTicketRow(exec.QueryRow(ctx, q, id, title, description, priority, customData))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errcode.ErrTicketAlreadyClosed
		}
		return nil, fmt.Errorf("update ticket: %w", err)
	}
	return ticket, nil
}

// resolveClosedOrMissing 更新命中 0 行时的定性：工单不存在 → 90001；已关闭 → 90004。
// 复用写入执行器：事务内不能再次向池取连接，且定性必须能看见事务自身写入。
func (r *TicketRepo) resolveClosedOrMissing(ctx context.Context, exec rowExec, id int64) error {
	var status string
	err := exec.QueryRow(ctx, `SELECT status FROM tickets WHERE id = $1`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return errcode.ErrTicketNotFound
	}
	if err != nil {
		return fmt.Errorf("resolve ticket state: %w", err)
	}
	if status == "closed" || status == "cancelled" {
		return errcode.ErrTicketAlreadyClosed
	}
	// 状态被并发迁移为其他值：以冲突语义拒绝（调用方重读后重试）
	return errcode.ErrConcurrentModification
}

// UpdateStatus 更新工单状态（状态机转换；fromStatus 乐观锁防并发漂移）
func (r *TicketRepo) UpdateStatus(ctx context.Context, id int64, fromStatus, toStatus string) error {
	return r.UpdateStatusTx(ctx, r.db, id, fromStatus, toStatus)
}

// UpdateStatusTx 事务内更新工单状态
// UpdateStatusTx 事务内状态迁移（CC1/CC2：WHERE status=$2 乐观锁锁定「期望旧状态」——
// 并发 Close 双写不再产生 closed→closed 脏事件；Close+Assign 竞态不再把 closed
// 工单复活为 assigned）。0 行 = 状态已漂移或工单不存在，由 resolveClosedOrMissing 定性。
func (r *TicketRepo) UpdateStatusTx(ctx context.Context, exec rowExec, id int64, fromStatus, toStatus string) error {
	// B10-4（E-2 拍定 a 案）：repo 层唯一状态写咽喉——status_changed_at 同语句
	// 同事务写入（零漂移窗口；存量路径与 S3a B3-1 转换端点全经此）
	tag, err := exec.Exec(ctx,
		`UPDATE tickets SET status = $3, updated_at = NOW(), status_changed_at = NOW() WHERE id = $1 AND status = $2`,
		id, fromStatus, toStatus)
	if err != nil {
		return fmt.Errorf("update ticket status: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return r.resolveClosedOrMissing(ctx, exec, id)
	}
	return nil
}

// UpdateAssignedToTx 事务内更新处理人（CC2：status<>'closed' 守卫——closed 工单
// 不可被分派/改派，消除并发 Close 后换处理人的窗口）
func (r *TicketRepo) UpdateAssignedToTx(ctx context.Context, exec rowExec, id int64, assignedTo *int64) error {
	tag, err := exec.Exec(ctx,
		`UPDATE tickets SET assigned_to = $2, updated_at = NOW() WHERE id = $1 AND status NOT IN ('closed','cancelled')`,
		id, assignedTo)
	if err != nil {
		return fmt.Errorf("update assigned_to: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return r.resolveClosedOrMissing(ctx, exec, id)
	}
	return nil
}

// eventActionDeleted ticket_events.action 受控枚举值（F-S6-2-4 字面量提常量）。
// 注：与 domainevent.Action（"ticket.deleted" 点路径）异名空间——此为事件表 action 列词表。
const eventActionDeleted = "deleted"

// Delete 物理删除工单。删除权限：全局 admin bypass + 2c 组织委托（org owner/admin、
// ancestor owner，见 04 §4.2）。关联表处理：ticket_comments / ticket_relations 由
// DB ON DELETE CASCADE 清理；ticket_events 为 SET NULL（000014）——事件行存活、
// ticket_id 悬空，同事务先写 action='deleted' 事件，审计链完整可追溯操作者（HC2）。
func (r *TicketRepo) Delete(ctx context.Context, id int64, actorUserID int64) error {
	tx, err := IAMDB(ctx, r.db).Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	if err := r.DeleteTx(ctx, tx, id, actorUserID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *TicketRepo) DeleteTx(ctx context.Context, tx pgx.Tx, id, actorUserID int64) error {
	// HTTP callers already hold this lock in their IAM transaction. Acquire
	// it here as well for the direct repository entry point.
	var lockedID int64
	err := tx.QueryRow(ctx, `SELECT id FROM tickets WHERE id=$1 FOR UPDATE`, id).Scan(&lockedID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errcode.ErrTicketNotFound
	}
	if err != nil {
		return fmt.Errorf("lock ticket for deletion: %w", err)
	}
	referenced, err := hasRiskTicketEvidence(ctx, tx, id, nil)
	if err != nil {
		return fmt.Errorf("check risk evidence for ticket deletion: %w", err)
	}
	if referenced {
		return errcode.ErrConflict
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO ticket_events (ticket_id, user_id, action, request_id) VALUES ($1, $2, $4, NULLIF($3, ''))`,
		id, actorUserID, reqid.From(ctx), eventActionDeleted); err != nil {
		// 23503 = 工单已不存在（重复/并发删除）→ 404，且无事件残留（BK-16 修正）
		if ec := MapForeignKeyViolation(err); ec != nil {
			return errcode.ErrTicketNotFound
		}
		return fmt.Errorf("write deleted event: %w", err)
	}
	tag, err := tx.Exec(ctx, `DELETE FROM tickets WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete ticket: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errcode.ErrTicketNotFound
	}
	return nil
}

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

// --- 事件日志 ---

// CreateEvent 记录工单事件（审计用）
func (r *TicketRepo) CreateEvent(ctx context.Context, e *model.TicketEvent) error {
	return r.CreateEventTx(ctx, r.db, e)
}

// CreateEventTx 事务内记录事件（request_id 从 ctx 取——03 §3.4 事件↔slog↔审计同键）
func (r *TicketRepo) CreateEventTx(ctx context.Context, exec rowExec, e *model.TicketEvent) error {
	const q = `INSERT INTO ticket_events (ticket_id, user_id, action, from_value, to_value, request_id)
		VALUES ($1, $2, $3, NULLIF($4, ''), NULLIF($5, ''), NULLIF($6, '')) RETURNING id, created_at`
	err := exec.QueryRow(ctx, q, e.TicketID, e.UserID, e.Action, e.FromValue, e.ToValue, reqid.From(ctx)).Scan(&e.ID, &e.CreatedAt)
	if err != nil {
		return fmt.Errorf("create event: %w", err)
	}
	return nil
}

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
			WHERE relation_type = $3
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

// --- helpers ---

func (r *TicketRepo) queryOne(ctx context.Context, q string, args ...any) (*model.Ticket, error) {
	row := IAMDB(ctx, r.db).QueryRow(ctx, q, args...)
	ticket, err := scanTicketRow(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errcode.ErrTicketNotFound
		}
		return nil, err
	}
	return ticket, nil
}

func scanTicketRow(row pgx.Row) (*model.Ticket, error) {
	var t model.Ticket
	err := row.Scan(
		&t.ID, &t.TypeCode, &t.Title, &t.Description, &t.Priority, &t.Status,
		&t.CreatedBy, &t.AssignedTo, &t.OrgID, &t.OrgPath, &t.CustomData, &t.SLADueAt,
		&t.StatusChangedAt, &t.EscalationSupervisor, &t.CreatedAt, &t.UpdatedAt,
		&t.HumanKey, &t.DefinitionVersion, &t.Revision, &t.WithdrawalEligible, // P1-A 修复（2026-11-01 审计）：列建而未读——详情/列表/导出/事件曾全程无编号
	)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func scanTicketCollectableRow(row pgx.CollectableRow) (*model.Ticket, error) {
	return scanTicketRow(row)
}

// joinConds 用 AND 连接 WHERE 条件（filter.Where 可能含 OR，需括号包裹）
func joinConds(conds []string) string {
	result := ""
	for i, c := range conds {
		if i > 0 {
			result += " AND "
		}
		// scope filter 可能含 OR，用括号包裹保证优先级正确
		if containsOr(c) {
			result += "(" + c + ")"
		} else {
			result += c
		}
	}
	return result
}

func containsOr(s string) bool {
	return strings.HasPrefix(s, "(") || strings.Contains(s, " OR ") || strings.Contains(s, " or ")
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
	err := r.db.QueryRow(ctx, q, args...).Scan(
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
	if err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM ticket_types WHERE code = $1)`, code).Scan(&exists); err != nil {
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
	tx, err := r.db.Begin(ctx)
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
	tx, err := r.db.Begin(ctx)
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

// CreateTicketTemplate 新建模模板（org_path 由 service 层解析后传入）
func (r *TicketRepo) CreateTicketTemplate(ctx context.Context, t *model.TicketTemplate) error {
	const q = `
		INSERT INTO ticket_templates
			(code, name, type_code, default_priority, default_fields, default_sla_minutes, org_id, org_path, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8::ltree, $9)
		RETURNING id, created_at, updated_at`
	err := r.db.QueryRow(ctx, q,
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
	err := r.db.QueryRow(ctx, q, args...).Scan(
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
	if err := r.db.QueryRow(ctx,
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
	tag, err := r.db.Exec(ctx, q, args...)
	if err != nil {
		return fmt.Errorf("delete ticket template: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return r.resolveTemplateVersionMiss(ctx, code, nil)
	}
	return nil
}

// UpdateEscalationSupervisorTx 事务内更新催办上级·人工指定（S10 B10-4——dd §31
// 基线档；幻影用户 FK 23503 → 400）。
func (r *TicketRepo) UpdateEscalationSupervisorTx(ctx context.Context, exec rowExec, id int64, supervisorID int64) error {
	_, err := exec.Exec(ctx,
		`UPDATE tickets SET escalation_supervisor_id = $2, updated_at = NOW() WHERE id = $1`,
		id, supervisorID)
	if ec := MapForeignKeyViolation(err); ec != nil {
		return errcode.New(ec.Code, "催办上级用户不存在")
	}
	return err
}

// ConfigTarget is additive to code-only deletion; missing conditions retain legacy behavior.
type ConfigTarget struct {
	ID      *int64
	Version *int
}

func (t ConfigTarget) matches(id int64, version int) bool {
	return (t.ID == nil || *t.ID == id) && (t.Version == nil || *t.Version == version)
}
