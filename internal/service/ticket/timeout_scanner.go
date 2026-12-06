// S10 B10-4 节点超时扫描器（10 号 §3.4/附录 A.5）：骑 CronScheduler（D18 维护型
// 口径），按工单绑定的定义版本解析 state 级 timeout_minutes → 候选查询
// （活跃单部分索引）→ 按 escalation 段催办水位判定 → Dispatch ticket.timeout
// （通知复用 S6 规则面——扫描器只发事件零新通知代码）。
//
// 收件人解析（E-1 拍定 2026-10-24——dd §31）：escalation.notify 目标 =
// assignee（处理人）∪ supervisor（**人工指定 escalation_supervisor_id 优先**；
// users.manager_id 档挂 M-HR 后接入；未指定=缺席不推导）。载荷锚点：
// to_assignee + cc_users=全部目标（种子规则 recipient_type=cc 一条规则全员可达）。
//
// ⚠ 落点注：03 号 A.6 engine 子包化（S3a B3-1）后本文件收拢至
// internal/service/ticket/engine/——子包未建前宿主 ticket 包。
package ticket

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/domainevent"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
)

// escalationDefaults 无 escalation 段时的缺省：单发一次（A.5 原始语义）。
const (
	defaultReminderIntervalMinutes = 240 // escalation 段缺省间隔（10 号 §3.4）
	defaultMaxReminders            = 3   // escalation 段缺省次数上限
)

// stateMeta transition_meta 的 state 级段（结构对齐 validateTransitionMeta）。
type stateMeta struct {
	TimeoutMinutes *int `json:"timeout_minutes"`
	SLADueHours    *int `json:"sla_due_hours"` // SLA 层 0.5（deadline 模型 A——进入状态时刻+N 小时=due）
	Escalation     *struct {
		Notify                  []string `json:"notify"`
		ReminderIntervalMinutes *int     `json:"reminder_interval_minutes"`
		MaxReminders            *int     `json:"max_reminders"`
	} `json:"escalation"`
}

// TimeoutScanner 超时扫描任务（service.ReentrantJob 实现——任意时刻中断/并发/
// 重复执行安全：事件 at-most-once + 水位 upsert 幂等）。
type TimeoutScanner struct {
	db       *pgxpool.Pool
	eventReg *domainevent.HookRegistry
	logger   *slog.Logger
	observe  bool // 观察模式：只记日志不发事件不耗水位（存量回填近似值防误报——E-2 拍定缓解①）
}

// NewTimeoutScanner observe=true 为发布安全默认（存量 status_changed_at 为
// updated_at 近似回填，首轮可能误报——观察确认后关闭）。
func NewTimeoutScanner(db *pgxpool.Pool, eventReg *domainevent.HookRegistry, observe bool, logger *slog.Logger) *TimeoutScanner {
	if logger == nil {
		logger = slog.Default()
	}
	return &TimeoutScanner{db: db, eventReg: eventReg, logger: logger, observe: observe}
}

// Observe 观察模式标记（cron-status 端点透出——运维确认首跑无异常后关闭）。
func (s *TimeoutScanner) Observe() bool { return s.observe }

// Handle 扫描一跑（CronScheduler tick 调用；错误上抛由调度器记失败+告警链）。
func (s *TimeoutScanner) Handle(ctx context.Context, _ json.RawMessage) error {
	rules, err := repository.NewTicketRepo(s.db).ListBoundTicketReminderRules(ctx)
	if err != nil {
		return err
	}
	scanned := 0
	for _, rule := range rules {
		metas := map[string]stateMeta{}
		if err := json.Unmarshal(rule.TransitionMeta, &metas); err != nil {
			s.logger.Warn("timeout_scan: bad transition_meta", "type", rule.TypeCode, "definition_version", rule.DefinitionVersion, "err", err)
			continue
		}
		for state, m := range metas {
			if state == StatusCancelled {
				continue
			}
			if m.TimeoutMinutes != nil && *m.TimeoutMinutes > 0 {
				n, err := s.scanState(ctx, rule, state, *m.TimeoutMinutes, m.Escalation)
				if err != nil {
					return fmt.Errorf("scan %s/%s: %w", rule.TypeCode, state, err)
				}
				scanned += n
			}
			// SLA 层 0.5：deadline 到期扫描（due 刻=进入状态+sla_due_hours）
			if m.SLADueHours != nil && *m.SLADueHours > 0 {
				n, err := s.scanDeadline(ctx, rule, state)
				if err != nil {
					return fmt.Errorf("deadline %s/%s: %w", rule.TypeCode, state, err)
				}
				scanned += n
			}
		}
	}
	if s.observe {
		s.logger.Warn("timeout_scan: OBSERVE MODE（不发送）", "candidates", scanned)
	} else if scanned > 0 {
		s.logger.Info("timeout_scan: dispatched", "events", scanned)
	}
	return nil
}

type candidateRow struct {
	createdBy              int64
	id                     int64
	humanKey               string
	typeCode               string
	priority               int
	title                  string
	assignedTo             *int64
	escalationSupervisorID *int64
	overdueMinutes         float64
}

func (s *TimeoutScanner) scanState(ctx context.Context, definition repository.BoundTicketReminderRules, state string, timeoutMinutes int, esc *stateMetaEscalation) (int, error) {
	notify, interval, maxReminders := escalationPlan(esc)
	if maxReminders <= 0 {
		return 0, nil
	}
	wantAssignee, wantSupervisor := false, false
	for _, target := range notify {
		wantAssignee = wantAssignee || target == "assignee"
		wantSupervisor = wantSupervisor || target == "supervisor"
	}
	// 候选窗口 LIMIT 500 只装「本轮可催」的单：已催满（reminder_count ≥ max）与间隔未到（last_reminder_at
	// 在 interval 内）在 SQL 层排除——修前两类单仍占名额、循环里 shouldRemind=false 跳过，前 500 个催满后
	// 第 501+ 个永不催办（静默饿死）。shouldRemind 仍复核一次作并发/边界兜底。
	rows, err := s.db.Query(ctx, `
		SELECT id, COALESCE(human_key, ''), `+repository.TicketSummaryTitleSQL+`, type_code, priority, created_by, assigned_to, escalation_supervisor_id,
		       EXTRACT(EPOCH FROM (NOW() - status_changed_at)) / 60.0
		FROM tickets
		WHERE type_code = $1 AND definition_version = $8 AND status = $2
		  AND (($6 AND assigned_to IS NOT NULL) OR ($7 AND escalation_supervisor_id IS NOT NULL))
		  AND status_changed_at < NOW() - make_interval(mins => $3)
		  AND NOT EXISTS (
		        SELECT 1 FROM ticket_reminders tr
		        WHERE tr.ticket_id = tickets.id AND tr.state = $2
		          AND (tr.reminder_count >= $4
		               OR tr.last_reminder_at > NOW() - make_interval(mins => $5)))
		ORDER BY id LIMIT 500`, definition.TypeCode, state, timeoutMinutes, maxReminders, interval, wantAssignee, wantSupervisor, definition.DefinitionVersion)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	cands, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (candidateRow, error) {
		var c candidateRow
		return c, r.Scan(&c.id, &c.humanKey, &c.title, &c.typeCode, &c.priority, &c.createdBy, &c.assignedTo, &c.escalationSupervisorID, &c.overdueMinutes)
	})
	if err != nil {
		return 0, err
	}

	sent := 0
	for _, c := range cands {
		next, ok, err := s.shouldRemind(ctx, c.id, state, interval, maxReminders)
		if err != nil {
			return sent, err
		}
		if !ok {
			continue
		}
		if s.observe {
			sent++
			s.logger.Warn("timeout_scan: overdue candidate (observe, not sent)",
				"ticket", c.id, "type", definition.TypeCode, "state", state,
				"overdue_minutes", int64(c.overdueMinutes))
			continue
		}
		if !s.emitTimeout(c, state, notify, next) {
			continue // no dispatched event: preserve this ticket's reminder budget
		}
		// 先发后记水位：bumpReminder 失败则本轮已发而水位未进 → 下轮重发（at-most-once 退化为 at-least-once）。
		// 权衡取向=宁重发勿漏催（催办是提醒非账务）；反向「先记后发」在 emit 失败时漏一次且计数已耗。审计 #20 登记。
		if err := s.bumpReminder(ctx, c.id, state); err != nil {
			return sent, err
		}
		sent++
	}
	return sent, nil
}

// stateMetaEscalation escalation 段独立别名（scanState 传参清晰）。
type stateMetaEscalation = struct {
	Notify                  []string `json:"notify"`
	ReminderIntervalMinutes *int     `json:"reminder_interval_minutes"`
	MaxReminders            *int     `json:"max_reminders"`
}

// escalationPlan 展开催办计划：无段=单发 assignee；有段按 notify/interval/max
// （缺省 240 分钟/3 次——10 号 §3.4）。
func escalationPlan(esc *stateMetaEscalation) (notify []string, interval, maxReminders int) {
	notify = []string{"assignee"}
	interval, maxReminders = defaultReminderIntervalMinutes, defaultMaxReminders
	if esc == nil {
		return notify, interval, 1 // 无段=单发一次（A.5 原始语义）
	}
	if len(esc.Notify) > 0 {
		notify = esc.Notify
	}
	if esc.ReminderIntervalMinutes != nil && *esc.ReminderIntervalMinutes > 0 {
		interval = *esc.ReminderIntervalMinutes
	}
	if esc.MaxReminders != nil && *esc.MaxReminders >= 0 {
		maxReminders = *esc.MaxReminders
	}
	return notify, interval, maxReminders
}

// shouldRemind 水位判定：返回（本次是第几次催办, 是否应发, err）——次数供载荷
// {{ticket.reminder_count}} 渲染（种子模板 000064）。
func (s *TimeoutScanner) shouldRemind(ctx context.Context, ticketID int64, state string, interval, maxReminders int) (int, bool, error) {
	if maxReminders <= 0 {
		return 0, false, nil
	}
	var count int
	var last *time.Time
	err := s.db.QueryRow(ctx,
		`SELECT reminder_count, last_reminder_at FROM ticket_reminders WHERE ticket_id = $1 AND state = $2`,
		ticketID, state).Scan(&count, &last)
	if errors.Is(err, pgx.ErrNoRows) {
		return 1, true, nil
	}
	if err != nil {
		return 0, false, err
	}
	if count >= maxReminders {
		return 0, false, nil
	}
	if last == nil {
		return count + 1, true, nil
	}
	if time.Since(*last) > time.Duration(interval)*time.Minute {
		return count + 1, true, nil
	}
	return 0, false, nil
}

// bumpReminder 水位 +1（upsert 幂等——并发双跑经 advisory lock 已挡，残余竞态
// 至多多计一次催办，可接受）。
func (s *TimeoutScanner) bumpReminder(ctx context.Context, ticketID int64, state string) error {
	_, err := s.db.Exec(ctx, `
		INSERT INTO ticket_reminders (ticket_id, state, reminder_count, last_reminder_at)
		VALUES ($1, $2, 1, NOW())
		ON CONFLICT (ticket_id, state)
		DO UPDATE SET reminder_count = ticket_reminders.reminder_count + 1, last_reminder_at = NOW()`,
		ticketID, state)
	return err
}

// emitTimeout 组装目标集并发事件。目标解析（dd §31）：
// assignee=处理人；supervisor=人工指定 escalation_supervisor_id（manager_id 档
// 挂 M-HR；未指定=缺席不推导）。cc_users=全部目标（种子规则 recipient_type=cc）。
func (s *TimeoutScanner) emitTimeout(c candidateRow, state string, notify []string, reminderCount int) bool {
	if s.eventReg == nil {
		return false
	}
	var targets []string
	wantSupervisor, wantAssignee := false, false
	for _, n := range notify {
		if n == "assignee" {
			wantAssignee = true
		}
		if n == "supervisor" {
			wantSupervisor = true
		}
	}
	var toAssignee string
	if wantAssignee && c.assignedTo != nil {
		toAssignee = strconv.FormatInt(*c.assignedTo, 10)
		targets = append(targets, toAssignee)
	}
	var toSupervisor string
	if wantSupervisor && c.escalationSupervisorID != nil {
		toSupervisor = strconv.FormatInt(*c.escalationSupervisorID, 10)
		targets = append(targets, toSupervisor)
	}
	if len(targets) == 0 {
		return false // 无可送达目标（未指派且无上级）——不发空事件
	}
	payload := domainevent.Payload{
		"title": c.title, "status": state, "type_code": c.typeCode, "priority": c.priority,
	}
	if c.humanKey != "" {
		payload["human_key"] = c.humanKey
	} else {
		payload["human_key"] = strconv.FormatInt(c.id, 10)
	}
	if toAssignee != "" {
		payload["to_assignee"] = toAssignee
	}
	if toSupervisor != "" {
		payload["to_supervisor"] = toSupervisor
	}
	payload["cc_users"] = joinIDs(targets)
	payload["overdue_minutes"] = int64(c.overdueMinutes)
	payload["reminder_count"] = reminderCount
	s.eventReg.Dispatch(context.Background(), withTicketIdentity(domainevent.DomainEvent{
		BizType: domainevent.BizTicket, Action: domainevent.TicketTimeout,
		BizID:     strconv.FormatInt(c.id, 10),
		Payload:   payload,
		Timestamp: time.Now(),
	}, c.createdBy))
	return true
}

func joinIDs(ids []string) string {
	out := ""
	for i, id := range ids {
		if i > 0 {
			out += ","
		}
		out += id
	}
	return out
}

// scanDeadline deadline 到期扫描（SLA 层 0.5——模型 A 截止时间戳语义）：
// 命中 emit ticket.deadline（收件人=assignee∪人工指定上级，与 timeout 同构——
// deadline:state 水位去重）。due 写入点在 Transition commit 后按 to 态 sla_due_hours 计算。
func (s *TimeoutScanner) scanDeadline(ctx context.Context, definition repository.BoundTicketReminderRules, state string) (int, error) {
	cands, err := deadlineCandidates(ctx, s.db, definition, state)
	if err != nil {
		return 0, err
	}
	notify := []string{"assignee", "supervisor"}
	sent := 0
	for _, c := range cands {
		if s.observe {
			sent++
			s.logger.Warn("deadline_scan: overdue candidate (observe, not sent)", "ticket", c.id, "state", state)
			continue
		}
		if !s.emitDeadline(c, state, notify) {
			continue // no target yet: assigning one later must still notify
		}
		if err := s.bumpReminder(ctx, c.id, "deadline:"+state); err != nil {
			return sent, err
		}
		sent++
	}
	return sent, nil
}

// Filter before limiting so neither delivered tickets nor missing recipients fill the window.
func deadlineCandidates(ctx context.Context, db repository.RowQuerier, definition repository.BoundTicketReminderRules, state string) ([]candidateRow, error) {
	rows, err := db.Query(ctx, `
		SELECT id, COALESCE(human_key, ''), `+repository.TicketSummaryTitleSQL+`, type_code, priority, created_by, assigned_to, escalation_supervisor_id
		FROM tickets
		WHERE type_code = $1 AND definition_version = $3 AND status = $2
		  AND sla_due_at IS NOT NULL AND sla_due_at < NOW()
		  AND (assigned_to IS NOT NULL OR escalation_supervisor_id IS NOT NULL)
		  AND NOT EXISTS (SELECT 1 FROM ticket_reminders r
		                  WHERE r.ticket_id = tickets.id AND r.state = 'deadline:' || $2)
		ORDER BY sla_due_at ASC, id ASC LIMIT 500`, definition.TypeCode, state, definition.DefinitionVersion)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (candidateRow, error) {
		var c candidateRow
		err := r.Scan(&c.id, &c.humanKey, &c.title, &c.typeCode, &c.priority, &c.createdBy, &c.assignedTo, &c.escalationSupervisorID)
		return c, err
	})
}

// emitDeadline 到期事件（cc_users=assignee∪上级——timeout 同构）。
func (s *TimeoutScanner) emitDeadline(c candidateRow, state string, notify []string) bool {
	if s.eventReg == nil {
		return false
	}
	var targets []string
	var toAssignee string
	if c.assignedTo != nil {
		toAssignee = strconv.FormatInt(*c.assignedTo, 10)
		targets = append(targets, toAssignee)
	}
	if c.escalationSupervisorID != nil {
		targets = append(targets, strconv.FormatInt(*c.escalationSupervisorID, 10))
	}
	if len(targets) == 0 {
		return false
	}
	payload := domainevent.Payload{"title": c.title, "status": state, "type_code": c.typeCode, "priority": c.priority}
	if c.humanKey != "" {
		payload["human_key"] = c.humanKey
	} else {
		payload["human_key"] = strconv.FormatInt(c.id, 10)
	}
	payload["to_assignee"] = toAssignee
	payload["cc_users"] = joinIDs(targets)
	s.eventReg.Dispatch(context.Background(), withTicketIdentity(domainevent.DomainEvent{
		BizType: domainevent.BizTicket, Action: domainevent.TicketDeadline,
		BizID:   strconv.FormatInt(c.id, 10),
		Payload: payload, Timestamp: time.Now(),
	}, c.createdBy))
	return true
}
