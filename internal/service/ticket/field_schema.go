package ticket

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/exprcalc"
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
	err = s.withAdminCommand(ctx, "/api/v1/ticket-types/fields/replace", nil, func(ctx context.Context) error {
		return s.ticketRepo.ReplaceTypeFields(ctx, code, fields, version, current.ID)
	})
	return warnings, err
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

// FieldImpact B1-5 每字段在途使用计数（全量替换前的变更代价提示——软告警
// 不阻断）。返回 = field_key → 在途工单数。
func (s *Service) FieldImpact(ctx context.Context, typeCode string) (map[string]int, error) {
	return s.ticketRepo.FieldImpact(ctx, typeCode)
}
