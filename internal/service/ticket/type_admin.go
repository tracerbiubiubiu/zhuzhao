package ticket

// IW3/BK-18：工单类型/字段/模板管理（写侧服务层）
// SSOT: docs/phase2/00 §9 BK-18、docs/phase3/12-frontend §2

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/exprcalc"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/jobs"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
)

// 000010 默认状态图（新类型缺省；与 DDL DEFAULT 保持一致）
const (
	defaultStates      = `["open","assigned","in_progress","pending_verify","closed","rejected"]`
	defaultTransitions = `{"open":["assigned","closed"],"assigned":["in_progress","open"],"in_progress":["pending_verify","rejected","closed"],"pending_verify":["closed","in_progress"],"closed":["open"],"rejected":["open"]}`
)

// 允许的字段类型（8 种，12-frontend §3.1 DynamicFormField 同构；richtext 第八种=B5-4，
// 05 号 §6——存储态 MD 源文本、服务端白名单渲染为 SSOT，只增不改）
var validFieldTypes = map[string]bool{
	"input": true, "textarea": true, "number": true, "date": true,
	"select": true, "multi_select": true, "tips": true, "richtext": true,
	// B1-6 批1（第 9/10/11 类型）：radio=与 select 同数据模型不同渲染；
	// rating=与 number 同模型；file=上传字段（object_key 数组——01 号 §2/§3.5）
	"radio": true, "rating": true, "file": true,
}

// RichtextMaxBytes richtext 字段 MD 源文本上限（防 custom_data JSONB 慢性膨胀——图片走对象存储
// 稳定 URL、禁 base64 内联为既定纪律，正文 256 KiB 远超工单叙述需求）；可随 B5-6 限制配置化入 KV。
// 导出供渲染端点同限（入站校验与渲染入口一致）。
const RichtextMaxBytes = 256 << 10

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
	if err := s.ticketRepo.CreateTicketType(ctx, t); err != nil {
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
	return s.ticketRepo.UpdateTicketType(ctx, code, req.Name, req.Description, statesPatch, transitionsPatch, metaPatch, req.IsActive, version, targetID...)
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
	return s.ticketRepo.DeleteTicketType(ctx, code, target...)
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

// ListTicketTypeFieldsAdmin 管理端字段读取（含 validate_regex）
func (s *Service) ListTicketTypeFieldsAdmin(ctx context.Context, typeCode string) ([]*model.TicketTypeField, error) {
	if _, err := s.ticketRepo.GetTicketType(ctx, typeCode); err != nil {
		return nil, err
	}
	return s.ticketRepo.ListTicketTypeFieldsAll(ctx, typeCode)
}

// FieldSoftWarning 锁死守卫软提示（保存可继续——在途计数提醒；A.5 2026-10-22
// 拍板：软提示=options 收窄/required false→true，借 impact 在途计数）。
type FieldSoftWarning struct {
	Field    string `json:"field"`
	Reason   string `json:"reason"`
	InFlight int    `json:"in_flight"`
}

// ReplaceTicketTypeFields 全量替换字段集（校验：key 唯一/类型枚举/select 选项/正则可编译）。
// 客户端version可选；旧字段预检前取父版本，写入CAS覆盖整个预检窗口。
func (s *Service) ReplaceTicketTypeFields(ctx context.Context, code string, req *model.ReplaceTypeFieldsRequest) ([]FieldSoftWarning, error) {
	if req.Version != nil && *req.Version <= 0 {
		return nil, errcode.New(errcode.ErrInvalidParams.Code, "version 须为正整数")
	}
	current, err := s.ticketRepo.GetTicketType(ctx, code)
	if err != nil {
		return nil, err
	}
	if req.ID != nil {
		if *req.ID <= 0 {
			return nil, errcode.ErrInvalidParams
		}
		if *req.ID != current.ID {
			return nil, errcode.ErrConcurrentModification
		}
	}
	version := req.Version
	if version != nil && int64(*version) != current.Version {
		return nil, errcode.ErrConcurrentModification
	}
	if version == nil {
		// 必须早于旧字段读取；否则旧空集预检可能搭配并发提交后的新版本。
		snapshotVersion := int(current.Version)
		version = &snapshotVersion
	}
	fields, err := validateFieldInputs(req.Fields)
	if err != nil {
		return nil, err
	}
	// B1-7 批2 锁死守卫（01 号 §2/A.5 拍板终版——兼容性判据版）：硬锁 400 =
	// 改 field_type / 改 field_key / 删除（按 key diff 新旧，判据=是否破坏已落库
	// 数据或旧单编辑）；软提示（可继续，借 impact 在途计数）= options 收窄 /
	// required false→true；余自由（label/排序/新增/formula/fetch/validation/
	// options 只增不减/required true→false）。首次定义（旧集空）不受锁。
	old, err := s.ticketRepo.ListTicketTypeFieldsAll(ctx, code)
	if err != nil {
		return nil, err
	}
	if err := checkFieldLock(old, fields); err != nil {
		return nil, err
	}
	if strings.Contains(string(current.TransitionMeta), `"collect_fields"`) {
		evidenceFields := make([]*model.TicketTypeField, len(fields))
		for i := range fields {
			evidenceFields[i] = &fields[i]
		}
		if err := validatePublishedEvidenceSpec(current.TransitionMeta, evidenceFields); err != nil {
			return nil, err
		}
	}
	if err := s.checkDictCodesExist(ctx, fields); err != nil {
		return nil, err
	}
	warnings := s.softFieldWarnings(ctx, code, old, fields)
	return warnings, s.ticketRepo.ReplaceTypeFields(ctx, code, fields, version, current.ID)
}

// checkFieldLock 锁死守卫硬锁面（纯函数便于测试）：旧集非空时，旧 key 必须全部
// 存在于新集（删/改 key 均表现为旧 key 缺失）且 field_type 不可变。
func checkFieldLock(old []*model.TicketTypeField, neu []model.TicketTypeField) error {
	if len(old) == 0 {
		return nil
	}
	newByKey := make(map[string]*model.TicketTypeField, len(neu))
	for i := range neu {
		newByKey[neu[i].FieldKey] = &neu[i]
	}
	for _, o := range old {
		n, ok := newByKey[o.FieldKey]
		if !ok {
			return errcode.New(errcode.ErrInvalidParams.Code,
				fmt.Sprintf("字段 %q 已有存量数据引用，删除/改 key 属硬锁不可达——锁死守卫（01 号 §2/A.5）", o.FieldKey))
		}
		if n.FieldType != o.FieldType {
			return errcode.New(errcode.ErrInvalidParams.Code,
				fmt.Sprintf("字段 %q 的 field_type 不可变更（%s → %s）——锁死守卫；如需换型请新建字段", o.FieldKey, o.FieldType, n.FieldType))
		}
	}
	return nil
}

// checkDictCodesExist B1-7 批2（三路F-B-8 收口）：字典引用保存期存在性校验——
// 保存期允许引用已停用的字典，运行期其启用集为空，存量选项仍可原样保留。
func (s *Service) checkDictCodesExist(ctx context.Context, fields []model.TicketTypeField) error {
	for i := range fields {
		f := &fields[i]
		if f.FieldType != "select" && f.FieldType != "multi_select" && f.FieldType != "radio" {
			continue
		}
		var elems []json.RawMessage
		if json.Unmarshal(f.FieldOptions, &elems) != nil || len(elems) != 1 {
			continue // 非单元素字典引用形态（具体选项列表）不查
		}
		var sv string
		if json.Unmarshal(elems[0], &sv) != nil || !strings.HasPrefix(sv, "dict:") {
			continue
		}
		code := strings.TrimPrefix(sv, "dict:")
		var exists bool
		if err := s.db.QueryRow(ctx,
			`SELECT EXISTS(SELECT 1 FROM dict_types WHERE code = $1)`, code).Scan(&exists); err != nil {
			return errcode.ErrInternal
		}
		if !exists {
			return errcode.New(errcode.ErrInvalidParams.Code,
				fmt.Sprintf("字段 %q 引用的字典 %q 不存在", f.FieldKey, code))
		}
	}
	return nil
}

// softFieldWarnings 软提示集（不阻断）：options 收窄 / required false→true，
// 附 FieldImpact 在途计数；计数查询失败静默降级为无计数提示（软语义不阻塞）。
func (s *Service) softFieldWarnings(ctx context.Context, code string, old []*model.TicketTypeField, neu []model.TicketTypeField) []FieldSoftWarning {
	if len(old) == 0 {
		return nil
	}
	newByKey := make(map[string]*model.TicketTypeField, len(neu))
	for i := range neu {
		newByKey[neu[i].FieldKey] = &neu[i]
	}
	type softRef struct{ field, reason string }
	var softs []softRef
	for _, o := range old {
		n, ok := newByKey[o.FieldKey]
		if !ok {
			continue // 硬锁已拦，此处不可达
		}
		if !o.Required && n.Required {
			softs = append(softs, softRef{o.FieldKey, "required 加严（false→true）——在途单编辑将按必填校验"})
		}
		if (o.FieldType == "select" || o.FieldType == "multi_select" || o.FieldType == "radio") && o.FieldType == n.FieldType {
			oldCode, oldDict := dictOptionReference(o.FieldOptions)
			newCode, newDict := dictOptionReference(n.FieldOptions)
			if string(o.FieldOptions) == string(n.FieldOptions) || (oldDict && newDict && oldCode == newCode) {
				continue // 同一引用没有旧字典快照，不能借原文空白差异推断历史变化。
			}
			// 此处仍在 ReplaceTypeFields 的事务前；有效字典值与 G2 同源，但错误不能当成空集。
			oldRaw, oldErr := s.expandDictOptionsStrict(ctx, s.db, o.FieldOptions)
			newRaw, newErr := s.expandDictOptionsStrict(ctx, s.db, n.FieldOptions)
			oldVals, err1 := optionValues(oldRaw)
			newVals, err2 := optionValues(newRaw)
			if oldErr != nil || newErr != nil || err1 != nil || err2 != nil {
				softs = append(softs, softRef{o.FieldKey, "options 影响无法评估——字典读取或选项解析失败，请核对在途单旧值"})
				continue
			}
			// 显式空集不允许新选。nil 只用于无选项约束的旧配置或运行时读取失败。
			if oldVals == nil && newVals != nil {
				softs = append(softs, softRef{o.FieldKey, "options 新增约束——原选项集不限制取值，现在仅允许配置的选项"})
			} else if newVals != nil && len(oldVals) > 0 {
				newSet := make(map[string]bool, len(newVals))
				for _, v := range newVals {
					newSet[v] = true
				}
				for _, v := range oldVals {
					if !newSet[v] {
						softs = append(softs, softRef{o.FieldKey, "options 收窄——在途单保留旧取值（编辑时可原样保留），但不可再新选"})
						break
					}
				}
			}
		}
	}
	if len(softs) == 0 {
		return nil
	}
	impact, err := s.FieldImpact(ctx, code)
	if err != nil {
		impact = nil // 软语义：计数失败降级为无计数
	}
	ws := make([]FieldSoftWarning, 0, len(softs))
	for _, sr := range softs {
		ws = append(ws, FieldSoftWarning{Field: sr.field, Reason: sr.reason, InFlight: impact[sr.field]})
	}
	return ws
}

// CreateTicketTemplate 新建模模板（type 须存在；org 须存在，org_path 服务端解析）
func (s *Service) CreateTicketTemplate(ctx context.Context, req *model.CreateTicketTemplateRequest, actorUserID int64) (*model.TicketTemplate, error) {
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
	return s.ticketRepo.UpdateTicketTemplate(ctx, code, req.Name, req.DefaultPriority, req.DefaultFields, req.DefaultSLAMinutes, req.Version, targetID...)
}

// DeleteTicketTemplate 删除模板
func (s *Service) DeleteTicketTemplate(ctx context.Context, code string, target ...repository.ConfigTarget) error {
	if len(target) > 1 || len(target) == 1 && (target[0].ID != nil && *target[0].ID <= 0 || target[0].Version != nil && *target[0].Version <= 0) {
		return errcode.ErrInvalidParams
	}
	return s.ticketRepo.DeleteTicketTemplate(ctx, code, target...)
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

// validateFieldInputs 字段输入校验；返回带排序/选项规整的领域字段列表
func validateFieldInputs(inputs []model.TicketTypeFieldInput) ([]model.TicketTypeField, error) {
	return validateFieldInputsWithSortDefaults(inputs, true)
}

func validateFieldInputsWithSortDefaults(inputs []model.TicketTypeFieldInput, applySortDefaults bool) ([]model.TicketTypeField, error) {
	seen := map[string]bool{}
	fields := make([]model.TicketTypeField, 0, len(inputs))
	for i, in := range inputs {
		if seen[in.FieldKey] {
			return nil, errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("field_key %q 重复", in.FieldKey))
		}
		seen[in.FieldKey] = true
		if !validFieldTypes[in.FieldType] {
			return nil, errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("field_type %q 不支持", in.FieldType))
		}
		f := model.TicketTypeField{
			FieldKey: in.FieldKey, FieldLabel: in.FieldLabel, FieldType: in.FieldType,
			FieldOptions: in.FieldOptions, FieldMeta: in.FieldMeta, Required: in.Required,
			ValidateRegex: in.ValidateRegex, SortOrder: in.SortOrder,
		}
		if applySortDefaults && f.SortOrder == 0 {
			f.SortOrder = (i + 1) * 10
		}
		// B1-3 formula 语法预检：field_meta.formula 非空时编译校验（附录 A.3——
		// 保存时即拒非法表达式；编译缓存零成本）。formula 只允许 number/input 型。
		if len(in.FieldMeta) > 0 {
			var meta struct {
				Formula string `json:"formula"`
			}
			if err := json.Unmarshal(in.FieldMeta, &meta); err != nil {
				return nil, errcode.New(errcode.ErrInvalidParams.Code,
					fmt.Sprintf("field_key %q 的 field_meta 须为 JSON 对象", in.FieldKey))
			}
			if meta.Formula != "" {
				if in.FieldType != "number" && in.FieldType != "input" {
					return nil, errcode.New(errcode.ErrInvalidParams.Code,
						fmt.Sprintf("field_key %q：formula 仅允许 number/input 型字段", in.FieldKey))
				}
				if err := exprcalc.CheckSyntax(meta.Formula); err != nil {
					return nil, errcode.New(errcode.ErrInvalidParams.Code,
						fmt.Sprintf("field_key %q 的 formula 语法错误: %v", in.FieldKey, err))
				}
			}
		}
		// select/multi_select/radio 选项规整：接受 ["a","b"] 或 [{"label","value"}]；空选项拒绝
		// （B1-6 批1：radio 与 select 同数据模型——G2/字典引用共用校验）
		if in.FieldType == "select" || in.FieldType == "multi_select" || in.FieldType == "radio" {
			values, err := optionValues(in.FieldOptions)
			if err != nil || len(values) == 0 {
				return nil, errcode.New(errcode.ErrInvalidParams.Code,
					fmt.Sprintf("字段 %q 为 select/multi_select，field_options 须为非空选项数组", in.FieldKey))
			}
		}
		if (in.FieldType == "number" || in.FieldType == "rating") && len(in.FieldOptions) > 0 {
			return nil, errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("字段 %q 为 %s，不接受 field_options", in.FieldKey, in.FieldType))
		}
		// B1-6 批1：file 的 field_options = 可选 MIME 白名单（字符串数组，元素含 "/"）
		if in.FieldType == "file" && len(in.FieldOptions) > 0 {
			var mimes []string
			if err := json.Unmarshal(in.FieldOptions, &mimes); err != nil {
				return nil, errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("字段 %q 为 file，field_options 须为 MIME 字符串数组", in.FieldKey))
			}
			for _, m := range mimes {
				if !strings.Contains(m, "/") {
					return nil, errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("字段 %q 的 MIME 白名单元素 %q 须形如 image/png", in.FieldKey, m))
				}
			}
		}
		// B1-6 批1：field_meta 布局键校验（col_span 1–24 / group 字符串 / visible_when 语法）
		if len(in.FieldMeta) > 0 {
			var layout struct {
				ColSpan     *int   `json:"col_span"`
				Group       string `json:"group"`
				VisibleWhen string `json:"visible_when"`
			}
			if err := json.Unmarshal(in.FieldMeta, &layout); err == nil {
				if layout.ColSpan != nil && (*layout.ColSpan < 1 || *layout.ColSpan > 24) {
					return nil, errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("字段 %q 的 col_span 须为 1–24", in.FieldKey))
				}
				if layout.VisibleWhen != "" {
					if err := exprcalc.CheckSyntax(layout.VisibleWhen); err != nil {
						return nil, errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("字段 %q 的 visible_when 语法错误: %v", in.FieldKey, err))
					}
				}
			}
		}
		if in.ValidateRegex != "" {
			if _, err := regexp.Compile(in.ValidateRegex); err != nil {
				return nil, errcode.New(errcode.ErrInvalidParams.Code,
					fmt.Sprintf("字段 %q 的 validate_regex 编译失败: %v", in.FieldKey, err))
			}
		}
		if f.FieldOptions == nil {
			f.FieldOptions = json.RawMessage("[]")
		}
		fields = append(fields, f)
	}
	// B1-7 批2 保存校验三件（A.5——走查定稿拍板）：①禁链式+引用存在性
	// （formula 标识符须为同列表存在的非 formula 数据字段——N1 终局）②fetch
	// 引用（trigger_by 存在且非 formula 字段、mapping 目标存在）③触发引用图
	// 无环（自触发边忽略——trigger_by 缺省即自身）。
	if err := checkFieldReferences(fields); err != nil {
		return nil, err
	}
	return fields, nil
}

// formulaOf 取 field_meta.formula（无则空串）。
func formulaOf(meta json.RawMessage) string {
	if len(meta) == 0 {
		return ""
	}
	var m struct {
		Formula string `json:"formula"`
	}
	_ = json.Unmarshal(meta, &m)
	return m.Formula
}

// fetchConfigOf 取 field_meta.fetch 投影（无 fetch 配置时 has=false）。
func fetchConfigOf(meta json.RawMessage) (triggerBy string, mapping map[string]string, has bool) {
	if len(meta) == 0 {
		return "", nil, false
	}
	var m struct {
		Fetch struct {
			Source struct {
				Type string `json:"type"`
			} `json:"source"`
			TriggerBy string            `json:"trigger_by"`
			Mapping   map[string]string `json:"mapping"`
		} `json:"fetch"`
	}
	if json.Unmarshal(meta, &m) != nil || m.Fetch.Source.Type == "" {
		return "", nil, false
	}
	return m.Fetch.TriggerBy, m.Fetch.Mapping, true
}

// visibleWhenOf 取 field_meta.visible_when（无则空串——B1-6 批1 条件显隐）。
func visibleWhenOf(meta json.RawMessage) string {
	if len(meta) == 0 {
		return ""
	}
	var m struct {
		VisibleWhen string `json:"visible_when"`
	}
	_ = json.Unmarshal(meta, &m)
	return m.VisibleWhen
}

// checkFieldReferences 保存期跨字段引用校验（纯函数）。
func checkFieldReferences(fields []model.TicketTypeField) error {
	byKey := make(map[string]*model.TicketTypeField, len(fields))
	formulaKeys := map[string]bool{}
	for i := range fields {
		byKey[fields[i].FieldKey] = &fields[i]
		if formulaOf(fields[i].FieldMeta) != "" {
			formulaKeys[fields[i].FieldKey] = true
		}
	}
	for i := range fields {
		f := &fields[i]
		if formula := formulaOf(f.FieldMeta); formula != "" {
			ids, err := exprcalc.Identifiers(formula)
			if err != nil {
				return errcode.New(errcode.ErrInvalidParams.Code,
					fmt.Sprintf("字段 %q 的 formula 解析失败: %v", f.FieldKey, err))
			}
			for _, id := range ids {
				if _, ok := byKey[id]; !ok {
					return errcode.New(errcode.ErrInvalidParams.Code,
						fmt.Sprintf("formula 字段 %q 引用了不存在的字段 %q——引用须为同 schema 数据字段", f.FieldKey, id))
				}
				if formulaKeys[id] {
					return errcode.New(errcode.ErrInvalidParams.Code,
						fmt.Sprintf("formula 字段 %q 引用了 formula 字段 %q——禁止 formula→formula 链式（N1 终局；组合能力归注册函数与 fetcher 接力）", f.FieldKey, id))
				}
			}
		}
		// B1-6 批1：visible_when 引用存在性（引用 formula 字段允许——快照语义与
		// A.3 级联注一致；不存在即保存期拼错）
		if vw := visibleWhenOf(f.FieldMeta); vw != "" {
			ids, err := exprcalc.Identifiers(vw)
			if err == nil {
				for _, id := range ids {
					if _, ok := byKey[id]; !ok {
						return errcode.New(errcode.ErrInvalidParams.Code,
							fmt.Sprintf("字段 %q 的 visible_when 引用了不存在的字段 %q", f.FieldKey, id))
					}
				}
			}
		}
		triggerBy, mapping, has := fetchConfigOf(f.FieldMeta)
		if !has {
			continue
		}
		trigger := triggerBy
		if trigger == "" {
			trigger = f.FieldKey // 缺省自触发（applyFetches 同款默认）
		}
		if _, ok := byKey[trigger]; !ok {
			return errcode.New(errcode.ErrInvalidParams.Code,
				fmt.Sprintf("字段 %q 的取数触发字段 %q 不存在", f.FieldKey, trigger))
		}
		if formulaKeys[trigger] {
			return errcode.New(errcode.ErrInvalidParams.Code,
				fmt.Sprintf("字段 %q 的取数触发字段 %q 是 formula 字段——时序不可能（链=取数→校验→公式）", f.FieldKey, trigger))
		}
		for src, dst := range mapping {
			if _, ok := byKey[dst]; !ok {
				return errcode.New(errcode.ErrInvalidParams.Code,
					fmt.Sprintf("字段 %q 的取数映射 %q→%q 目标字段不存在", f.FieldKey, src, dst))
			}
		}
	}
	return checkTriggerCycle(fields)
}

// checkTriggerCycle 触发引用图无环（边=trigger→取数目标；自环=缺省自触发，忽略）。
func checkTriggerCycle(fields []model.TicketTypeField) error {
	adj := map[string][]string{}
	for i := range fields {
		triggerBy, _, has := fetchConfigOf(fields[i].FieldMeta)
		if !has {
			continue
		}
		trigger := triggerBy
		if trigger == "" {
			trigger = fields[i].FieldKey
		}
		if trigger != fields[i].FieldKey {
			adj[trigger] = append(adj[trigger], fields[i].FieldKey)
		}
	}
	const (
		white, gray, black = 0, 1, 2
	)
	state := map[string]int{}
	var cycleAt string
	var dfs func(string) bool
	dfs = func(n string) bool {
		state[n] = gray
		for _, m := range adj[n] {
			if state[m] == gray {
				cycleAt = n + "↔" + m
				return true
			}
			if state[m] == white && dfs(m) {
				return true
			}
		}
		state[n] = black
		return false
	}
	for n := range adj {
		if state[n] == white && dfs(n) {
			return errcode.New(errcode.ErrInvalidParams.Code,
				fmt.Sprintf("取数触发引用图成环（%s）——环形接力保存被拒", cycleAt))
		}
	}
	return nil
}

// optionValues 抽取 select/multi_select 的 value 集合（兼容字符串数组与 {label,value} 对象数组）
func optionValues(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var elems []json.RawMessage
	if err := json.Unmarshal(raw, &elems); err != nil {
		return nil, err
	}
	values := make([]string, 0, len(elems))
	for _, e := range elems {
		var sv string
		if err := json.Unmarshal(e, &sv); err == nil {
			values = append(values, sv)
			continue
		}
		var ov struct {
			Value string `json:"value"`
		}
		if err := json.Unmarshal(e, &ov); err != nil || ov.Value == "" {
			return nil, fmt.Errorf("option 元素须为字符串或 {value}")
		}
		values = append(values, ov.Value)
	}
	return values, nil
}

// CustomDataMaxBytes custom_data JSONB 总量上限（拍板 P5 2026-10-21）：
// 未知键放行（向前兼容——白名单化会令带杂键的存量单无法 patch 保存），
// 但整体体量封顶防跨请求累加膨胀（TOAST/备份放大）；与 RichtextMaxBytes 同族。
const CustomDataMaxBytes = 64 << 10

// expandDictOptions 展开字典的启用选项。成功读到空集返回 []（无值可新选）。
// 读取故障返回 nil，保留 G2 不把读取故障升级为成员校验错误的策略。
func (s *Service) expandDictOptions(ctx context.Context, q repository.RowQuerier, raw json.RawMessage) json.RawMessage {
	expanded, err := s.expandDictOptionsStrict(ctx, q, raw)
	if err != nil {
		return nil
	}
	return expanded
}

func dictOptionReference(raw json.RawMessage) (string, bool) {
	var values []string
	if err := json.Unmarshal(raw, &values); err != nil || len(values) != 1 || !strings.HasPrefix(values[0], "dict:") {
		return "", false
	}
	return strings.TrimPrefix(values[0], "dict:"), true
}

// expandDictOptionsStrict 区分成功空集与读取故障，供变更影响提示使用；G2 包装仍采用 fail-open。
// 调用方显式传入池或事务，禁止在事务窗口内另向池取连接。
func (s *Service) expandDictOptionsStrict(ctx context.Context, q repository.RowQuerier, raw json.RawMessage) (json.RawMessage, error) {
	code, ok := dictOptionReference(raw)
	if !ok {
		return raw, nil
	}
	rows, err := q.Query(ctx,
		`SELECT code FROM dict_items WHERE type_code = $1 AND enabled
		  AND EXISTS (SELECT 1 FROM dict_types WHERE code = $1 AND enabled)
		  ORDER BY sort_order`, code)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	codes := make([]string, 0, 8)
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		codes = append(codes, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	b, err := json.Marshal(codes)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(b), nil
}

// validateCustomData 在同一 schema 与显隐快照下校验输入、剔除隐藏字段并重算可见公式。
// legacy 是 Update 从行锁内读取的旧 custom_data，仅允许已有选项值延续。
// Create 使用池，Update 复用事务连接。未知字段沿用前向兼容策略。
func (s *Service) validateCustomData(ctx context.Context, q repository.RowQuerier, typeCode string, customData json.RawMessage, legacy json.RawMessage, snapshots ...[]*model.TicketTypeField) (json.RawMessage, error) {
	// 总量封顶先于 schema 查询（无字段定义的类型同样受限——拍板 P5）
	if len(customData) > CustomDataMaxBytes {
		return nil, errcode.New(errcode.ErrInvalidParams.Code,
			fmt.Sprintf("custom_data 超过 %d KiB 上限", CustomDataMaxBytes>>10))
	}
	var fields []*model.TicketTypeField
	var err error
	if len(snapshots) > 0 {
		fields = snapshots[0]
	} else {
		fields, err = s.ticketRepo.ListTicketTypeFieldsTx(ctx, q, typeCode)
	}
	if err != nil || len(fields) == 0 {
		return customData, err // 无字段定义（或读取失败）不校验——读取失败随 Create 一起失败
	}
	if len(customData) == 0 {
		customData = json.RawMessage("{}")
	}
	var data map[string]json.RawMessage
	if err := json.Unmarshal(customData, &data); err != nil {
		return nil, errcode.New(errcode.ErrInvalidParams.Code, "custom_data 须为 JSON 对象")
	}
	var old map[string]json.RawMessage
	if len(legacy) > 0 {
		if err := json.Unmarshal(legacy, &old); err != nil {
			return nil, errcode.New(errcode.ErrInvalidParams.Code, "存量 custom_data 须为 JSON 对象")
		}
	}
	// B1-6 批1 条件显隐（01 号 §5 翻案）：G2 提交时跳过隐藏字段。求值 env=提交
	// 快照值；求值失败/非布尔结果视为可见（保守=校验更严，不静默放行隐藏值）。
	hidden := map[string]bool{}
	var envData map[string]any
	var envErr error
	var formulas []*model.TicketTypeField
	for _, f := range fields {
		vw := visibleWhenOf(f.FieldMeta)
		if vw == "" {
			continue
		}
		if envData == nil {
			envData = map[string]any{}
			envErr = json.Unmarshal(customData, &envData)
		}
		v, err := exprcalc.EvalFormula(vw, exprcalc.EvalEnv{Fields: envData, Context: withDictQuerier(ctx, q)})
		if err != nil {
			continue
		}
		if b, ok := v.(bool); ok && !b {
			hidden[f.FieldKey] = true
		}
	}
	for _, f := range fields {
		if hidden[f.FieldKey] {
			continue // required 不校验 + 值剔除（回写侧统一 prune）
		}
		// F-B-2 外审 P0 修复（2026-10-22）：field_options 为 dict: 引用时展开为
		// 真实字典项值集（optionValues 只见 ["dict:code"] 字面量，真实值全被拒）
		if f.FieldOptions != nil && (f.FieldType == "select" || f.FieldType == "multi_select" || f.FieldType == "radio") {
			f.FieldOptions = s.expandDictOptions(ctx, q, f.FieldOptions)
		}
		// B1-6 批1 file：required→至少 1 个 object_key（缺失/null/空数组均拒）
		if f.FieldType == "file" && f.Required {
			rawF, presentF := data[f.FieldKey]
			if !presentF || len(rawF) == 0 || string(rawF) == "null" || string(rawF) == "[]" {
				return nil, errcode.New(errcode.ErrInvalidParams.Code,
					fmt.Sprintf("字段 %q（%s）为必填（至少 1 个文件）", f.FieldKey, f.FieldLabel))
			}
		}
		// B1-6 批1 file：MIME 白名单对照（field_options 列表 × file_objects.mime_type
		// ——presign 钉入的声明锚点，G2 不可凭 object_key 后缀推断）
		if f.FieldType == "file" {
			var allow []string
			_ = json.Unmarshal(f.FieldOptions, &allow)
			if len(allow) > 0 {
				var keys []string
				if rawF, ok := data[f.FieldKey]; ok {
					_ = json.Unmarshal(rawF, &keys)
				}
				if len(keys) > 0 {
					// Update已持事务连接：MIME读与schema/字典读一样复用q，不能再向池取连接。
					rows, err := q.Query(ctx,
						`SELECT fo.mime_type FROM file_objects fo WHERE fo.object_key = ANY($1)`, keys)
					if err != nil {
						return nil, errcode.ErrInternal
					}
					mimes, err := pgx.CollectRows(rows, pgx.RowTo[string])
					if err != nil {
						return nil, errcode.ErrInternal
					}
					allowSet := map[string]bool{}
					for _, m := range allow {
						allowSet[m] = true
					}
					for _, m := range mimes {
						if m != "" && !allowSet[m] {
							return nil, errcode.New(errcode.ErrInvalidParams.Code,
								fmt.Sprintf("字段 %q 的文件类型 %q 不在白名单内", f.FieldKey, m))
						}
					}
				}
			}
		}
		raw, present := data[f.FieldKey]
		isEmpty := !present || len(raw) == 0 || string(raw) == "null" || string(raw) == `""`
		// 可见公式由服务器写入，不要求请求提供初始值。
		if formulaOf(f.FieldMeta) != "" {
			formulas = append(formulas, f)
			continue // 请求预览值与旧结果均由服务端产物替换，校验产物本身。
		}
		if f.Required && isEmpty {
			return nil, errcode.New(errcode.ErrInvalidParams.Code,
				fmt.Sprintf("字段 %q（%s）为必填", f.FieldKey, f.FieldLabel))
		}
		if isEmpty {
			continue
		}
		if err := validateFieldValue(f, raw, legacyOptionValues(f.FieldType, old[f.FieldKey])); err != nil {
			return nil, err
		}
	}
	if len(hidden) == 0 && len(formulas) == 0 {
		return customData, nil
	}
	if len(formulas) > 0 {
		if envData == nil {
			envErr = json.Unmarshal(customData, &envData)
		}
		if envErr != nil {
			return nil, errcode.New(errcode.ErrInvalidParams.Code, "custom_data 含无法求值的字段")
		}
	}
	for k := range hidden {
		delete(data, k)
		delete(envData, k)
	}
	if len(formulas) > 0 && data != nil {
		if err := applyFormulas(withFormulaDictLookup(ctx, q), formulas, data, envData); err != nil {
			return nil, err
		}
	}
	b, err := json.Marshal(data)
	if err != nil {
		return nil, errcode.ErrInternal
	}
	if len(b) > CustomDataMaxBytes {
		return nil, errcode.New(errcode.ErrInvalidParams.Code,
			fmt.Sprintf("custom_data 超过 %d KiB 上限", CustomDataMaxBytes>>10))
	}
	return json.RawMessage(b), nil
}

// applyFormulas 只写回公式产物，其他字段保留原 JSON 值。
func applyFormulas(ctx context.Context, fields []*model.TicketTypeField, data map[string]json.RawMessage, envData map[string]any) error {
	schema := make([]exprcalc.FormulaField, 0, len(fields))
	for _, f := range fields {
		schema = append(schema, exprcalc.FormulaField{Key: f.FieldKey, Formula: formulaOf(f.FieldMeta), Type: f.FieldType})
	}
	out, err := exprcalc.ApplyFormulasContext(ctx, schema, envData)
	if err != nil {
		return errcode.New(errcode.ErrInvalidParams.Code, err.Error())
	}
	for _, f := range fields {
		value, present := out[f.FieldKey]
		if f.Required && (!present || value == nil || value == "") {
			return errcode.New(errcode.ErrInvalidParams.Code,
				fmt.Sprintf("字段 %q（%s）为必填", f.FieldKey, f.FieldLabel))
		}
		if !present {
			continue
		}
		raw, err := json.Marshal(value)
		if err != nil {
			return errcode.ErrInternal
		}
		if err := validateFieldValue(f, raw, nil); err != nil {
			return err
		}
		data[f.FieldKey] = raw
	}
	return nil
}

func legacyOptionValues(fieldType string, raw json.RawMessage) []string {
	switch fieldType {
	case "select", "radio":
		var value string
		if err := json.Unmarshal(raw, &value); err == nil && value != "" {
			return []string{value}
		}
	case "multi_select":
		var values []string
		if err := json.Unmarshal(raw, &values); err == nil {
			return values
		}
	}
	return nil
}

// validateFieldValue 单字段类型/选项/正则校验。allowed=存量放行值集（nil/空=无
// 存量延续）：select/radio 值∈allowed 即视为存量延续跳过成员校验（其余校验照常）；
// multi_select 元素 ⊆ 旧元素∪选项集（旧元素放行、全新元素仍须在选项内）。
func validateFieldValue(f *model.TicketTypeField, raw json.RawMessage, allowed []string) error {
	switch f.FieldType {
	case "input", "textarea":
		var sv string
		if err := json.Unmarshal(raw, &sv); err != nil {
			return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("字段 %q 须为字符串", f.FieldKey))
		}
	case "richtext":
		// MD 源文本（存储态纯文本——05 号 §6）；渲染/消毒在服务端出站侧，入站只收字符串+上限
		var sv string
		if err := json.Unmarshal(raw, &sv); err != nil {
			return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("字段 %q 须为 Markdown 字符串", f.FieldKey))
		}
		if len(sv) > RichtextMaxBytes {
			return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("字段 %q 正文超过 %d KiB 上限", f.FieldKey, RichtextMaxBytes>>10))
		}
	case "number", "rating": // B1-6 批1：rating 与 number 同数据模型
		var nv float64
		if err := json.Unmarshal(raw, &nv); err != nil {
			return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("字段 %q 须为数字", f.FieldKey))
		}
	case "date":
		var sv string
		if err := json.Unmarshal(raw, &sv); err != nil {
			return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("字段 %q 须为日期字符串", f.FieldKey))
		}
		if _, err := time.Parse("2006-01-02", sv); err != nil {
			return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("字段 %q 日期格式须为 YYYY-MM-DD", f.FieldKey))
		}
	case "select", "radio": // B1-6 批1：radio 与 select 同数据模型（单值字符串+选项成员）
		var sv string
		if err := json.Unmarshal(raw, &sv); err != nil {
			return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("字段 %q 须为字符串选项", f.FieldKey))
		}
		values, _ := optionValues(f.FieldOptions)
		if values != nil && !contains(values, sv) && !contains(allowed, sv) {
			return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("字段 %q 取值 %q 不在选项内", f.FieldKey, sv))
		}
	case "file": // B1-6 批1：object_key 数组（形态校验；required/MIME 在 validateCustomData）
		var arr []string
		if err := json.Unmarshal(raw, &arr); err != nil {
			return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("字段 %q 须为 object_key 字符串数组", f.FieldKey))
		}
		for _, k := range arr {
			if k == "" {
				return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("字段 %q 含空 object_key", f.FieldKey))
			}
		}
	case "multi_select":
		var arr []string
		if err := json.Unmarshal(raw, &arr); err != nil {
			return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("字段 %q 须为字符串数组", f.FieldKey))
		}
		values, _ := optionValues(f.FieldOptions)
		if values != nil {
			for _, v := range arr {
				if !contains(values, v) && !contains(allowed, v) {
					return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("字段 %q 取值 %q 不在选项内", f.FieldKey, v))
				}
			}
		}
	case "tips":
		// 说明块无值
	}
	if f.ValidateRegex != "" {
		var sv string
		if err := json.Unmarshal(raw, &sv); err == nil {
			re, err2 := regexp.Compile(f.ValidateRegex)
			if err2 == nil && !re.MatchString(sv) {
				return errcode.New(errcode.ErrInvalidParams.Code, fmt.Sprintf("字段 %q 不匹配校验规则", f.FieldKey))
			}
		}
	}
	return nil
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
