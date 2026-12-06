package repository

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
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
		`SELECT custom_data FROM tickets WHERE id=$1 AND status NOT IN ('closed','rejected','cancelled') FOR UPDATE`, ticketID).Scan(&cd)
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
		WHERE id = $1 AND status NOT IN ('closed','rejected','cancelled')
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
	if slices.Contains(ticketTerminalStatuses, status) {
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
		`UPDATE tickets SET assigned_to = $2, updated_at = NOW() WHERE id = $1 AND status NOT IN ('closed','rejected','cancelled')`,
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
