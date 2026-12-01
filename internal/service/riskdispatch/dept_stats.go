// B2 第 7 项「个人派单与部门统计」读取/聚合接缝（kickoff 计划第 7 项 + §1 口径）。
//
// 口径契约：
//   - 当前待办 = 在办派单组（risk_dispatch_groups.ended_at IS NULL），归属 = 组责任人
//     （owner_user_id，派单合同的责任主体；工单 assigned_to 属工单域状态，本接缝不混用），
//     部门 = 该责任人**现势主部门**（user_orgs.is_primary 查询时点读取）；
//   - 历史统计 = 派单成功记录全量，归属 = 组行冻结的 owner_user_id + owner_org_at_dispatch，
//     不随后续调部门/主体软删改写；
//   - 权限检查先于计数 = 先取风险与工单当前可见集的交集。工单可见性复用首页/
//     工单列表 GetFilter，解析失败或未显式豁免的空谓词一律 fail-closed 拒绝
//     计数（沿 resource.Filter IW4 哨兵纪律）；可见性谓词压在聚合前的行级过滤上，
//     不可见票不进任何计数；
//   - 部门仅归属展示 = 部门列只做统计分桶与展示，本接缝不产出任何按部门放行的授权
//     事实——桶的部门只用于匹配已经获权的行；
//   - 工单目标组织不随迁 = tickets.org_id 恒为派单合同目标组织，责任人调部门不改写
//     工单归属，本接缝只读不改。
//
// 在职/删除约定（沿项目真实字段）：现势主部门 = users.deleted_at IS NULL 的主体的
// user_orgs 主部门行；主体软删后归 0 桶（未归属），停用（status<>1）不动组织归属、
// 在办票不消失；owner_org_at_dispatch 为 0/NULL（派单时无主部门）同样归 0 桶。
// 端点级 L1（菜单 GET + Casbin）由组合根挂接，本接缝只承担行级可见性与聚合。
package riskdispatch

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
)

// TicketVisibilityFilter 工单当前可见性谓词端口：复用首页/工单列表当前可见票过滤
// （ticket 资源 GetFilter 同源）。组合根用 GetFilter 薄适配（测试含参考形状），
// 本包不 import ticket——沿 TicketCreator 端口同款域边界。
//
// 谓词以未别名 tickets 为行源，使用适配器返回的绑定参数顺序。
// 全局管理员的显式豁免不消费行谓词，其余主体均须执行类型可见性。
type TicketVisibilityFilter interface {
	VisibleTicketsWhere(ctx context.Context, actorID int64) (where string, args []any, unscoped bool, err error)
}

// DeptTodoRow 当前待办部门汇总行（展示归属；计数已过当前权限过滤）。
type DeptTodoRow struct {
	DeptID                   int64  `json:"dept_id,string"` // 责任人现主部门（0 = 未归属）
	DeptName                 string `json:"dept_name"`
	OpenTickets              int64  `json:"open_tickets"`
	OpenRisks                int64  `json:"open_risks"`
	OverdueOpenRisks         int64  `json:"overdue_open_risks"`
	OpenRisksWithoutDeadline int64  `json:"open_risks_without_deadline"`
}

// DeptHistoryRow 历史派单部门汇总行（按派单成功时冻结的责任人 + 部门）。
type DeptHistoryRow struct {
	OwnerUserID    int64  `json:"owner_user_id,string"`
	OwnerName      string `json:"owner_name"` // 软删主体为空串（冻结行不消失）
	DeptID         int64  `json:"dept_id,string"`
	DeptName       string `json:"dept_name"`
	DeptUnrecorded bool   `json:"dept_unrecorded,omitempty"` // 区分历史中同样显示为 0 的 NULL 与 0 分桶
	Dispatches     int64  `json:"dispatches"`
	Tickets        int64  `json:"tickets"`
	Risks          int64  `json:"risks"`
}

type DepartmentStatsResult struct {
	AsOf    time.Time            `json:"as_of"`
	Current []DeptTodoRow        `json:"current"`
	History []DeptHistoryRow     `json:"history"`
	Detail  *DeptStatsDetailPage `json:"detail,omitempty"`
}

type DeptStatsDetailKind string

const (
	DeptCurrentTickets DeptStatsDetailKind = "current_tickets"
	DeptCurrentRisks   DeptStatsDetailKind = "current_risks"
	DeptCurrentOverdue DeptStatsDetailKind = "current_overdue_risks"
	DeptHistoryTickets DeptStatsDetailKind = "history_tickets"
	DeptHistoryRisks   DeptStatsDetailKind = "history_risks"
)

func (k DeptStatsDetailKind) IsHistory() bool {
	return k == DeptHistoryTickets || k == DeptHistoryRisks
}

type DeptStatsDetailQuery struct {
	Kind           DeptStatsDetailKind
	DeptID         int64
	OwnerUserID    int64
	DeptUnrecorded bool
	Page           int
	PageSize       int
	AsOf           time.Time
}

type DeptStatsDetailItem struct {
	ID    int64  `json:"id,string"`
	Title string `json:"title"`
}

type DeptStatsDetailPage struct {
	List     []DeptStatsDetailItem `json:"list"`
	Total    int64                 `json:"total"`
	Page     int                   `json:"page"`
	PageSize int                   `json:"page_size"`
}

// DeptStats 部门读取/聚合接缝（只读投影，不产生任何授权事实）。
type DeptStats struct {
	visibility TicketVisibilityFilter
}

// NewDeptStats 装配：注入工单可见性谓词端口（组合根接 GetFilter 适配器）。
func NewDeptStats(visibility TicketVisibilityFilter) *DeptStats {
	return &DeptStats{visibility: visibility}
}

// CurrentTodoByDept 当前待办按责任人现主部门汇总。
// 权限先于计数：先解析可见性（失败即返回错误、零计数），再对行级过滤后的在办组聚合。
func (s *DeptStats) CurrentTodoByDept(ctx context.Context, db Reader, actorID int64) ([]DeptTodoRow, error) {
	sql, args, err := s.assemble(ctx, actorID, deptCurrentRows)
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, sql+deptTodoTotals, args...)
	if err != nil {
		return nil, fmt.Errorf("query dept todo stats: %w", err)
	}
	defer rows.Close()
	out := []DeptTodoRow{}
	for rows.Next() {
		var row DeptTodoRow
		if err := rows.Scan(&row.DeptID, &row.DeptName, &row.OpenTickets, &row.OpenRisks,
			&row.OverdueOpenRisks, &row.OpenRisksWithoutDeadline); err != nil {
			return nil, fmt.Errorf("scan dept todo stats: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate dept todo stats: %w", err)
	}
	return out, nil
}

// HistoryByDispatchDept 历史派单按派单成功时冻结的责任人与部门汇总。
// 同一可见性合同：不可见票的派单记录不进当前查询者的计数。
func (s *DeptStats) HistoryByDispatchDept(ctx context.Context, db Reader, actorID int64) ([]DeptHistoryRow, error) {
	sql, args, err := s.assemble(ctx, actorID, deptHistoryRows)
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, sql+deptHistoryTotals, args...)
	if err != nil {
		return nil, fmt.Errorf("query dept history stats: %w", err)
	}
	defer rows.Close()
	out := []DeptHistoryRow{}
	for rows.Next() {
		var row DeptHistoryRow
		if err := rows.Scan(&row.OwnerUserID, &row.OwnerName, &row.DeptID, &row.DeptName,
			&row.DeptUnrecorded, &row.Dispatches, &row.Tickets, &row.Risks); err != nil {
			return nil, fmt.Errorf("scan dept history stats: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate dept history stats: %w", err)
	}
	return out, nil
}

// DetailByDept pages the exact rows used by the corresponding distinct count.
func (s *DeptStats) DetailByDept(ctx context.Context, db Reader, actorID int64, query DeptStatsDetailQuery) (DeptStatsDetailPage, error) {
	out := DeptStatsDetailPage{Page: query.Page, PageSize: query.PageSize}
	scope, id, title := deptCurrentRows, "risk_id", "risk_title"
	switch query.Kind {
	case DeptCurrentTickets, DeptHistoryTickets:
		id, title = "ticket_id", "ticket_title"
	case DeptCurrentRisks, DeptCurrentOverdue, DeptHistoryRisks:
	default:
		return out, errcode.ErrInvalidParams
	}
	if query.Kind.IsHistory() {
		scope = deptHistoryRows
	}
	sql, args, err := s.assemble(ctx, actorID, scope)
	if err != nil {
		return out, err
	}
	bind := func(value any) string {
		args = append(args, value)
		return "$" + strconv.Itoa(len(args))
	}
	where := "dept_id IS NOT DISTINCT FROM "
	if query.Kind.IsHistory() {
		var frozenDept *int64
		if !query.DeptUnrecorded {
			frozenDept = &query.DeptID
		}
		where += bind(frozenDept) + "::bigint AND owner_user_id = " + bind(query.OwnerUserID)
	} else {
		where += bind(query.DeptID) + "::bigint"
	}
	if query.Kind == DeptCurrentOverdue {
		where += " AND " + deptOpenRisk + " AND deadline < " + bind(query.AsOf)
	}
	limit, offset := bind(query.PageSize), bind(int64(query.Page-1)*int64(query.PageSize))
	sql += fmt.Sprintf(`, matched AS (
		SELECT DISTINCT %s AS id, %s AS title FROM dept_rows WHERE %s
	), page_rows AS (
		SELECT id, title FROM matched ORDER BY id LIMIT %s OFFSET %s
	)
	SELECT (SELECT COUNT(*) FROM matched),
	       COALESCE(jsonb_agg(jsonb_build_object('id', id::text, 'title', title) ORDER BY id), '[]'::jsonb)
	FROM page_rows`, id, title, where, limit, offset)
	if err := db.QueryRow(ctx, sql, args...).Scan(&out.Total, &out.List); err != nil {
		return out, fmt.Errorf("query dept stats detail: %w", err)
	}
	return out, nil
}

// deptVisibilitySlot 模板中可见性谓词的落位标记。
const deptVisibilitySlot = "/*visibility*/"

// assemble 先解析可见性（先于计数），再把谓词压进模板行级过滤位。
func (s *DeptStats) assemble(ctx context.Context, actorID int64, template string) (string, []any, error) {
	if s == nil || s.visibility == nil || actorID <= 0 {
		return "", nil, errcode.ErrNoPermission
	}
	where, args, unscoped, err := s.visibility.VisibleTicketsWhere(ctx, actorID)
	if err != nil {
		return "", nil, fmt.Errorf("resolve ticket visibility: %w", err)
	}
	slot := ""
	if unscoped {
		// 显式豁免（全局管理员）：不再行级过滤；参数随谓词一并弃用。
		args = nil
	} else {
		if strings.TrimSpace(where) == "" {
			// 沿 resource.Filter 哨兵纪律（IW4）：未显式豁免的空谓词不是合法全量，
			// fail-closed 拒绝计数，绝不静默放开。
			return "", nil, fmt.Errorf("empty ticket visibility predicate: %w", errcode.ErrForbidden)
		}
		slot = " AND (" + where + ")"
	}
	actorParam := "$" + strconv.Itoa(len(args)+1)
	args = append(args, actorID)
	links := "WITH visible_links AS (" + repository.RiskDispatchVisibleLinksSQL(actorParam) + "), "
	return links + strings.Replace(template, deptVisibilitySlot, slot, 1), args, nil
}

// Keep the current/history membership of counts and details in one row source each.
const deptCurrentRows = `dept_rows AS (
SELECT COALESCE(cur.org_id, 0) AS dept_id, COALESCE(cur.org_name, '') AS dept_name,
       g.ticket_id, ` + repository.TicketSummaryTitleSQL + ` AS ticket_title, l.risk_id, l.risk_title, l.risk_status, l.deadline
FROM risk_dispatch_groups g
JOIN tickets ON tickets.id = g.ticket_id /*visibility*/
JOIN visible_links l ON l.group_id = g.id AND l.ended_at IS NULL
LEFT JOIN LATERAL (
       SELECT uo.org_id, o.name AS org_name
       FROM user_orgs uo
       JOIN users u ON u.id = uo.user_id AND u.deleted_at IS NULL
       JOIN organizations o ON o.id = uo.org_id
       WHERE uo.user_id = g.owner_user_id AND uo.is_primary
       LIMIT 1
     ) cur ON true
WHERE g.ended_at IS NULL
)`

const deptOpenRisk = `risk_status IN ('new', 'assessed', 'remediating', 'pending_verify')`

const deptTodoTotals = `
SELECT dept_id, dept_name,
       COUNT(DISTINCT ticket_id),
       COUNT(DISTINCT risk_id),
       COUNT(DISTINCT risk_id) FILTER (WHERE ` + deptOpenRisk + ` AND deadline < CURRENT_TIMESTAMP),
       COUNT(DISTINCT risk_id) FILTER (WHERE ` + deptOpenRisk + ` AND deadline IS NULL)
FROM dept_rows
GROUP BY dept_id, dept_name
ORDER BY dept_id`

const deptHistoryRows = `dept_rows AS (
SELECT COALESCE(g.owner_at_dispatch, g.owner_user_id) AS owner_user_id,
       COALESCE(NULLIF(u.real_name, ''), u.username, '') AS owner_name,
       g.owner_org_at_dispatch AS dept_id, COALESCE(o.name, '') AS dept_name,
       g.id AS group_id, g.ticket_id, ` + repository.TicketSummaryTitleSQL + ` AS ticket_title, l.risk_id, l.risk_title
FROM risk_dispatch_groups g
JOIN tickets ON tickets.id = g.ticket_id /*visibility*/
JOIN visible_links l ON l.group_id = g.id
LEFT JOIN users u ON u.id = COALESCE(g.owner_at_dispatch, g.owner_user_id) AND u.deleted_at IS NULL
LEFT JOIN organizations o ON o.id = g.owner_org_at_dispatch
)`

const deptHistoryTotals = `
SELECT owner_user_id, owner_name, COALESCE(dept_id, 0), dept_name, dept_id IS NULL,
       COUNT(DISTINCT group_id), COUNT(DISTINCT ticket_id), COUNT(DISTINCT risk_id)
FROM dept_rows
GROUP BY owner_user_id, owner_name, dept_id, dept_name
ORDER BY COALESCE(dept_id, 0), owner_user_id, dept_id IS NULL`
