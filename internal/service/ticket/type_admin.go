package ticket

// IW3/BK-18：工单类型/字段/模板管理（写侧服务层）
// 类型配置与工单规则见 docs/modules/ticket.md。

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/jobs"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
)

// 000010 默认状态图（新类型缺省；与 DDL DEFAULT 保持一致）
const (
	defaultStates      = `["open","assigned","in_progress","pending_verify","closed","rejected"]`
	defaultTransitions = `{"open":["assigned","closed"],"assigned":["in_progress","open"],"in_progress":["pending_verify","rejected","closed"],"pending_verify":["closed","in_progress"],"closed":["open"],"rejected":["open"]}`
)

// CreateTicketType 新建类型（states/transitions 缺省默认图）
func (s *Service) CreateTicketType(ctx context.Context, req *model.CreateTicketTypeRequest) (*model.TicketType, error) {
	states := json.RawMessage(req.States)
	if len(states) == 0 {
		states = json.RawMessage(defaultStates)
	}
	transitions := json.RawMessage(req.Transitions)
	if len(transitions) == 0 {
		transitions = json.RawMessage(defaultTransitions)
	}
	if err := validateTypeGraphWithEdges(states, transitions, true); err != nil {
		return nil, err
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	policy := req.ReadPolicy
	if policy == "" {
		policy = "participants_only"
	}
	if policy != "participants_only" && policy != "inherit" && policy != "role_restricted" {
		return nil, errcode.ErrInvalidParams
	}
	if (policy == "role_restricted") != (len(req.ReadRoleCodes) > 0) {
		return nil, errcode.ErrInvalidParams
	}
	t := &model.TicketType{
		ReadPolicy: policy, ReadRoleCodes: req.ReadRoleCodes,
		Code: req.Code, Name: req.Name, Description: req.Description,
		States: states, Transitions: transitions, IsActive: isActive,
	}
	if err := s.withAdminCommand(ctx, definitionTypePath, nil, func(ctx context.Context) error {
		return s.ticketRepo.CreateTicketType(ctx, t)
	}); err != nil {
		return nil, err
	}
	return t, nil
}

// UpdateTicketType 更新类型（patch；code 不可改）。
// 客户端version仍可选；图/meta写使用同一持久快照校验并CAS，防止并发半图交错。
func (s *Service) UpdateTicketType(ctx context.Context, code string, req *model.UpdateTicketTypeRequest) (*model.TicketType, error) {
	if req.Version != nil && *req.Version <= 0 {
		return nil, errcode.New(errcode.ErrInvalidParams.Code, "version 须为正整数")
	}
	targetID := []int64{}
	if req.ID != nil {
		if *req.ID <= 0 {
			return nil, errcode.ErrInvalidParams
		}
		targetID = append(targetID, *req.ID)
	}
	version := req.Version
	statesPatch, transitionsPatch, metaPatch := req.States, req.Transitions, req.TransitionMeta
	graphChanged := len(req.States) > 0 || len(req.Transitions) > 0
	activating := req.IsActive != nil && *req.IsActive
	if graphChanged || len(req.TransitionMeta) > 0 || activating {
		// 同一个持久快照同时提供缺省半图、meta键域和服务端CAS版本。
		stateList, current, err := s.metaKeyDomain(ctx, code, req.States)
		if err != nil {
			return nil, err
		}
		if req.ID != nil && *req.ID != current.ID {
			return nil, errcode.ErrConcurrentModification
		}
		targetID = []int64{current.ID}
		if version != nil && int64(*version) != current.Version {
			return nil, errcode.ErrConcurrentModification
		}
		states, transitions := req.States, req.Transitions
		if len(states) == 0 {
			states = current.States
		}
		if len(transitions) == 0 {
			transitions = current.Transitions
		}
		// The editor can round-trip the whole graph while disabling a type.
		// Preserve an unchanged legacy graph so it can be disabled before repair.
		meta := req.TransitionMeta
		if len(meta) == 0 {
			meta = current.TransitionMeta
		}
		retainingDisabledConfig := req.IsActive != nil && !*req.IsActive &&
			sameJSONConfig(states, current.States) &&
			sameJSONConfig(transitions, current.Transitions) &&
			sameJSONConfig(meta, current.TransitionMeta)
		if retainingDisabledConfig {
			statesPatch, transitionsPatch, metaPatch = nil, nil, nil
		} else {
			if graphChanged || activating {
				if err := validateTypeGraph(states, transitions); err != nil {
					return nil, err
				}
			}
			if err := validateTransitionMeta(stateList, meta); err != nil {
				return nil, err
			}
			var transitionMap map[string][]string
			if err := json.Unmarshal(transitions, &transitionMap); err != nil {
				return nil, errcode.New(errcode.ErrInvalidParams.Code, "transitions 须为对象")
			}
			if err := validateTransitionEdges(stateList, transitionMap, meta, s.actionReg.validatePostActions); err != nil {
				return nil, err
			}
			if strings.Contains(string(meta), `"collect_fields"`) {
				fields, err := s.ticketRepo.ListTicketTypeFieldsAll(ctx, code)
				if err != nil {
					return nil, err
				}
				if err := validatePublishedEvidenceSpec(meta, fields); err != nil {
					return nil, err
				}
			}
		}
		if version == nil {
			// 兼容无version客户端，拒绝预检之后已变更的父配置。
			snapshotVersion := int(current.Version)
			version = &snapshotVersion
		}
	}
	return adminCommandValue(ctx, s, "/api/v1/ticket-types/update", nil, func(ctx context.Context) (*model.TicketType, error) {
		return s.ticketRepo.UpdateTicketType(ctx, code, req.Name, req.Description, statesPatch, transitionsPatch, metaPatch, req.IsActive, version, targetID...)
	})
}

func sameJSONConfig(left, right json.RawMessage) bool {
	equal, err := jobs.EqualParams(left, right)
	return err == nil && equal
}

// metaKeyDomain 取 meta 键域判定的 states+transitions 基线：请求带 states 用请求值，
// 否则读存量。返回 (states, 存量类型对象供 transitions 读取)。
func (s *Service) metaKeyDomain(ctx context.Context, code string, reqStates json.RawMessage) ([]string, *model.TicketType, error) {
	t, err := s.ticketRepo.GetTicketType(ctx, code)
	if err != nil {
		return nil, nil, err
	}
	var stateList []string
	if len(reqStates) > 0 {
		if err := json.Unmarshal(reqStates, &stateList); err != nil {
			return nil, nil, errcode.New(errcode.ErrInvalidParams.Code, "states 须为字符串数组")
		}
		return stateList, t, nil
	}
	if err := json.Unmarshal(t.States, &stateList); err != nil {
		return nil, nil, errcode.New(errcode.ErrInvalidParams.Code, "存量 states 解析失败")
	}
	return stateList, t, nil
}

// validateTransitionMeta B10-4：state 级节点元数据结构校验（键⊆states；值含
// timeout_minutes>0 与 escalation 可选嵌套段——notify⊆{assignee,supervisor}、
// reminder_interval_minutes/max_reminders>0）。零 DB 纯函数（单测直测）。
func validateTransitionMeta(states []string, meta json.RawMessage) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(meta, &m); err != nil {
		return errcode.New(errcode.ErrInvalidParams.Code, "transition_meta 须为对象")
	}
	set := map[string]bool{}
	for _, st := range states {
		set[st] = true
	}
	for state, raw := range m {
		if !set[state] {
			if strings.Contains(state, ">") {
				continue // "from>to" 转换级键（S3a B3-1）——归 ValidateTransitionMeta 校验
			}
			return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("transition_meta 键 %q 不在 states 中", state))
		}
		var seg struct {
			TimeoutMinutes *int `json:"timeout_minutes"`
			SLADueHours    *int `json:"sla_due_hours"` // S3a 随窗件 SLA 层 0.5（deadline 模型 A）
			Escalation     *struct {
				Notify                  []string `json:"notify"`
				ReminderIntervalMinutes *int     `json:"reminder_interval_minutes"`
				MaxReminders            *int     `json:"max_reminders"`
			} `json:"escalation"`
		}
		if err := json.Unmarshal(raw, &seg); err != nil {
			return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("transition_meta[%q] 结构不合法", state))
		}
		if seg.TimeoutMinutes != nil && *seg.TimeoutMinutes <= 0 {
			return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("transition_meta[%q].timeout_minutes 须为正整数", state))
		}
		if seg.SLADueHours != nil && *seg.SLADueHours <= 0 {
			return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("transition_meta[%q].sla_due_hours 须为正整数", state))
		}
		if e := seg.Escalation; e != nil {
			for _, n := range e.Notify {
				if n != "assignee" && n != "supervisor" {
					return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("transition_meta[%q].escalation.notify 含未知目标 %q（assignee/supervisor）", state, n))
				}
			}
			// 下限 5 分钟：S6 通知链有 60s 同单同动作节流窗（06 号 §5.2 投递语义），
			// 催办间隔若小于节流窗会被吞——校验层挡在配置面而非发送面
			if e.ReminderIntervalMinutes != nil && *e.ReminderIntervalMinutes < 5 {
				return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("transition_meta[%q].escalation.reminder_interval_minutes 须 ≥5 分钟（小于通知节流窗会被吞）", state))
			}
			if e.MaxReminders != nil && *e.MaxReminders < 0 {
				return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("transition_meta[%q].escalation.max_reminders 须为非负整数", state))
			}
		}
	}
	return nil
}

// ConfigTarget 为配置删除的可选稳定身份/版本条件，保持 handler 经 service 分层。
type ConfigTarget = repository.ConfigTarget

// DeleteTicketType 删除类型（有工单/模板引用禁删 → ErrConflict，走停用/先清模板）
func (s *Service) DeleteTicketType(ctx context.Context, code string, target ...repository.ConfigTarget) error {
	if len(target) > 1 || len(target) == 1 && (target[0].ID != nil && *target[0].ID <= 0 || target[0].Version != nil && *target[0].Version <= 0) {
		return errcode.ErrInvalidParams
	}
	return s.withAdminCommand(ctx, "/api/v1/ticket-types/delete", nil, func(ctx context.Context) error {
		return s.ticketRepo.DeleteTicketType(ctx, code, target...)
	})
}

// ListTicketTypesFor 列表入口：includeInactive 仅 admin/superadmin 生效（否则忽略该参数）
func (s *Service) ListTicketTypesFor(ctx context.Context, actorUserID int64, includeInactive bool) ([]*model.TicketType, error) {
	if !includeInactive {
		return s.ticketRepo.ListTicketTypes(ctx)
	}
	roles, err := s.getRoles(ctx, actorUserID)
	if err != nil {
		return nil, err
	}
	if HasRole(roles, "admin") || HasRole(roles, "superadmin") {
		return s.ticketRepo.ListTicketTypesAdmin(ctx)
	}
	return s.ticketRepo.ListTicketTypes(ctx)
}

// CreateTicketTemplate 新建模模板（type 须存在；org 须存在，org_path 服务端解析）
func (s *Service) CreateTicketTemplate(ctx context.Context, req *model.CreateTicketTemplateRequest, actorUserID int64) (*model.TicketTemplate, error) {
	return adminCommandValue(ctx, s, "/api/v1/ticket-templates", &actorUserID, func(ctx context.Context) (*model.TicketTemplate, error) {
		if _, err := s.ticketRepo.GetTicketType(ctx, req.TypeCode); err != nil {
			return nil, err
		}
		if req.DefaultPriority != 0 && (req.DefaultPriority < 1 || req.DefaultPriority > 4) {
			return nil, errcode.New(errcode.ErrInvalidParams.Code, "default_priority 须为 1–4")
		}
		org, err := s.orgRepo.FindByID(ctx, req.OrgID)
		if err != nil {
			return nil, err
		}
		t := &model.TicketTemplate{
			Code: req.Code, Name: req.Name, TypeCode: req.TypeCode,
			DefaultPriority: req.DefaultPriority, DefaultFields: req.DefaultFields,
			DefaultSLAMinutes: req.DefaultSLAMinutes,
			OrgID:             org.ID, OrgPath: org.Path, CreatedBy: actorUserID,
		}
		if err := s.ticketRepo.CreateTicketTemplate(ctx, t); err != nil {
			return nil, err
		}
		return t, nil
	})
}

// UpdateTicketTemplate 更新模板（patch；code/type/org 不可改）。
// P1-3：req.Version 可选乐观锁——传了才校验（nil = 旧行为）。
func (s *Service) UpdateTicketTemplate(ctx context.Context, code string, req *model.UpdateTicketTemplateRequest) (*model.TicketTemplate, error) {
	if req.Version != nil && *req.Version <= 0 {
		return nil, errcode.New(errcode.ErrInvalidParams.Code, "version 须为正整数")
	}
	if req.DefaultPriority != nil && (*req.DefaultPriority < 1 || *req.DefaultPriority > 4) {
		return nil, errcode.New(errcode.ErrInvalidParams.Code, "default_priority 须为 1–4")
	}
	var targetID []int64
	if req.ID != nil {
		if *req.ID <= 0 {
			return nil, errcode.ErrInvalidParams
		}
		targetID = append(targetID, *req.ID)
	}
	return adminCommandValue(ctx, s, "/api/v1/ticket-templates/update", nil, func(ctx context.Context) (*model.TicketTemplate, error) {
		return s.ticketRepo.UpdateTicketTemplate(ctx, code, req.Name, req.DefaultPriority, req.DefaultFields, req.DefaultSLAMinutes, req.Version, targetID...)
	})
}

// DeleteTicketTemplate 删除模板
func (s *Service) DeleteTicketTemplate(ctx context.Context, code string, target ...repository.ConfigTarget) error {
	if len(target) > 1 || len(target) == 1 && (target[0].ID != nil && *target[0].ID <= 0 || target[0].Version != nil && *target[0].Version <= 0) {
		return errcode.ErrInvalidParams
	}
	return s.withAdminCommand(ctx, "/api/v1/ticket-templates/delete", nil, func(ctx context.Context) error {
		return s.ticketRepo.DeleteTicketTemplate(ctx, code, target...)
	})
}

// validateTypeGraph states 必须为非空字符串数组；transitions 必须为
// {from: [to...]} 且端点均在 states 内
func validateTypeGraph(states, transitions json.RawMessage) error {
	return validateTypeGraphWithEdges(states, transitions, false)
}

func validateTypeGraphWithEdges(states, transitions json.RawMessage, creating bool) error {
	var stateList []string
	if err := json.Unmarshal(states, &stateList); err != nil {
		return errcode.New(errcode.ErrInvalidParams.Code, "states 须为字符串数组")
	}
	set := map[string]bool{}
	for _, st := range stateList {
		if strings.TrimSpace(st) == "" || strings.TrimSpace(st) != st {
			return errcode.New(errcode.ErrInvalidParams.Code, "states 不可包含空白状态")
		}
		if set[st] {
			return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("states 包含重复状态 %q", st))
		}
		set[st] = true
	}
	if len(set) == 0 {
		return errcode.New(errcode.ErrInvalidParams.Code, "states 不能为空")
	}
	for _, required := range []string{StatusOpen, StatusAssigned, StatusClosed} {
		if !set[required] {
			return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("states 必须保留内置状态 %q（建票、分派及关闭所需）", required))
		}
	}
	var trans map[string][]string
	if err := json.Unmarshal(transitions, &trans); err != nil {
		return errcode.New(errcode.ErrInvalidParams.Code, "transitions 须为 {from: [to...]} 对象")
	}
	for from, tos := range trans {
		if !set[from] {
			return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("transitions.from %q 不在 states 中", from))
		}
		for _, to := range tos {
			if !set[to] {
				return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("transitions.to %q 不在 states 中", to))
			}
		}
	}
	if creating {
		// Create has no edge metadata. Reserved withdrawal edges require it.
		return validateTransitionEdges(stateList, trans, nil, nil)
	}
	return nil
}

// ListTicketTypes 工单类型列表
func (s *Service) ListTicketTypes(ctx context.Context) ([]*model.TicketType, error) {
	return s.ticketRepo.ListTicketTypes(ctx)
}

// ListTicketTypeFields 工单类型字段定义
func (s *Service) ListTicketTypeFields(ctx context.Context, typeCode string) ([]*model.TicketTypeField, error) {
	return s.ticketRepo.ListTicketTypeFields(ctx, typeCode)
}

// ListTicketTemplates 工单模板列表
func (s *Service) ListTicketTemplates(ctx context.Context) ([]*model.TicketTemplate, error) {
	return s.ticketRepo.ListTicketTemplates(ctx)
}

// GetTicketTemplate 按 code 查询工单模板
func (s *Service) GetTicketTemplate(ctx context.Context, code string) (*model.TicketTemplate, error) {
	return s.ticketRepo.GetTicketTemplate(ctx, code)
}
