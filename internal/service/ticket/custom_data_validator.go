package ticket

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/datafetcher"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/exprcalc"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
)

// RichtextMaxBytes richtext 字段 MD 源文本上限（防 custom_data JSONB 慢性膨胀——图片走对象存储
// 稳定 URL、禁 base64 内联为既定纪律，正文 256 KiB 远超工单叙述需求）；可随 B5-6 限制配置化入 KV。
// 导出供渲染端点同限（入站校验与渲染入口一致）。
const RichtextMaxBytes = 256 << 10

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

// applyFetches B1-4 取数联动（A.4）：从 field_meta 组装 FetchField 投影 →
// datafetcher.ApplyFetches 回写。失败不阻塞（A.4 失败策略）——missed 记日志。
func (s *Service) applyFetches(typeCode string, customData json.RawMessage, actorUserID int64, fields []*model.TicketTypeField) json.RawMessage {
	if s.fetcherReg == nil || len(fields) == 0 {
		return customData
	}
	var schema []datafetcher.FetchField
	for _, f := range fields {
		if len(f.FieldMeta) == 0 {
			continue
		}
		var meta struct {
			Fetch struct {
				Source    datafetcher.FetchSource `json:"source"`
				TriggerBy string                  `json:"trigger_by"`
				Mapping   map[string]string       `json:"mapping"`
			} `json:"fetch"`
		}
		if err := json.Unmarshal(f.FieldMeta, &meta); err != nil || meta.Fetch.Source.Type == "" {
			continue
		}
		ff := datafetcher.FetchField{
			Key: f.FieldKey, Source: meta.Fetch.Source,
			TriggerBy: meta.Fetch.TriggerBy, Mapping: meta.Fetch.Mapping,
		}
		if ff.TriggerBy == "" {
			ff.TriggerBy = f.FieldKey
		}
		schema = append(schema, ff)
	}
	if len(schema) == 0 {
		return customData
	}
	var data map[string]any
	if err := json.Unmarshal(customData, &data); err != nil || data == nil {
		return customData
	}
	out, missed, err := datafetcher.ApplyFetches(s.fetcherReg, schema, data, datafetcher.Actor{UserID: actorUserID})
	if err != nil {
		return customData // 取数面错误不阻塞提交
	}
	if len(missed) > 0 {
		slog.Warn("ticket fetch linkage missed", "type_code", typeCode, "missed", missed)
	}
	b, err := json.Marshal(out)
	if err != nil {
		return customData
	}
	return json.RawMessage(b)
}

// mergeCustomData custom_data 增量 patch 合并（B5-4）：patch 须为 JSON 对象；其键覆盖基线，
// 值为 JSON null 的键删除（清空字段）；基线为空按空对象起算。返回合并后的紧凑 JSON。
func mergeCustomData(base, patch json.RawMessage) (json.RawMessage, error) {
	merged := map[string]json.RawMessage{}
	if len(base) > 0 {
		if err := json.Unmarshal(base, &merged); err != nil {
			return nil, err
		}
		if merged == nil {
			merged = map[string]json.RawMessage{}
		}
	}
	var p map[string]json.RawMessage
	if err := json.Unmarshal(patch, &p); err != nil || p == nil {
		return nil, fmt.Errorf("custom_data patch must be a JSON object")
	}
	for k, v := range p {
		if string(v) == "null" {
			delete(merged, k)
			continue
		}
		merged[k] = v
	}
	return json.Marshal(merged)
}
