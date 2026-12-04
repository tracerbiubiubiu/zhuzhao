package ticket

import (
	"bytes"
	"cmp"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
)

const promotionFormat = 1
const promotionMaxEntities = 32

var promotionCodePattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,49}$`)
var promotionChangeRefPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$`)
var promotionDigestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
var promotionObjectKeyPattern = regexp.MustCompile(`(?:^|[^a-z0-9_])(?:tickets|avatars)/[a-z0-9]`)

func promotionInvalid(message string) error {
	return errcode.New(errcode.ErrInvalidParams.Code, message)
}

func promotionConflict(message string) error {
	return errcode.New(errcode.ErrConflict.Code, message)
}

func promotionTypeAllowed(code string) bool {
	return promotionCodePattern.MatchString(code) && code != "incident" && code != "request" && code != "risk_remediation"
}

func promotionSelection(types, templates []string) error {
	if len(types) == 0 || len(types)+len(templates) > promotionMaxEntities {
		return promotionInvalid("至少选择一种类型，实体合计最多 32 项")
	}
	for i, keys := range [][]string{types, templates} {
		seen := make(map[string]bool)
		for _, key := range keys {
			if !promotionCodePattern.MatchString(key) || i == 0 && !promotionTypeAllowed(key) || seen[key] {
				return promotionInvalid("包含受保护、无效或重复的实体键")
			}
			seen[key] = true
		}
	}
	return nil
}

// Preserve exact JSON numbers and array order while making object keys
// deterministic. The syntax check also rejects duplicate keys in raw fields.
func promotionJSON(raw json.RawMessage, absent string) (json.RawMessage, error) {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return json.RawMessage(absent), nil
	}
	if !jsontext.Value(raw).IsValid() {
		return nil, promotionInvalid("配置包含无效或重复的 JSON 字段")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, promotionInvalid("配置不是有效 JSON")
	}
	return json.Marshal(value)
}

func promotionFields(fields []*model.TicketTypeField) []model.TicketTypeFieldInput {
	out := make([]model.TicketTypeFieldInput, 0, len(fields))
	for _, field := range fields {
		out = append(out, model.TicketTypeFieldInput{FieldKey: field.FieldKey, FieldLabel: field.FieldLabel,
			FieldType: field.FieldType, FieldOptions: field.FieldOptions, FieldMeta: field.FieldMeta,
			Required: field.Required, ValidateRegex: field.ValidateRegex, SortOrder: field.SortOrder})
	}
	return out
}

func promotionTypeFrom(t *model.TicketType, fields []*model.TicketTypeField) model.PromotionType {
	return model.PromotionType{Code: t.Code, Name: t.Name, Description: t.Description,
		States: t.States, Transitions: t.Transitions, TransitionMeta: t.TransitionMeta,
		DefaultSLAHours: t.DefaultSLAHours, Fields: promotionFields(fields)}
}

// Accept only documented portable metadata. For example, fetch descriptors
// can contain external service identities and are outside this first release.
type promotionFieldMeta struct {
	ColSpan     *int   `json:"col_span"`
	Group       string `json:"group"`
	VisibleWhen string `json:"visible_when"`
	Formula     string `json:"formula"`
}

type promotionEdgeMeta struct {
	Label           string   `json:"label"`
	CommentRequired bool     `json:"comment_required"`
	Roles           []string `json:"roles"`
	Validator       string   `json:"validator"`
	CollectFields   []struct {
		Key      string `json:"key"`
		Required bool   `json:"required"`
	} `json:"collect_fields"`
	PostActions []json.RawMessage `json:"post_actions"`
}

func promotionTransitionMetadata(raw json.RawMessage) ([]string, error) {
	var metadata map[string]json.RawMessage
	if err := json.Unmarshal(raw, &metadata); err != nil {
		return nil, promotionInvalid("流程元数据须为对象")
	}
	validators := make([]string, 0, len(metadata))
	for key, segment := range metadata {
		if !strings.Contains(key, ">") {
			var node stateMeta
			if err := jsonv2.Unmarshal(segment, &node, jsonv2.RejectUnknownMembers(true)); err != nil {
				return nil, promotionInvalid("状态包含不能晋级的扩展或引用")
			}
			continue
		}
		var edge promotionEdgeMeta
		if err := jsonv2.Unmarshal(segment, &edge, jsonv2.RejectUnknownMembers(true)); err != nil {
			return nil, promotionInvalid("转换包含不能晋级的扩展或引用")
		}
		if len(edge.PostActions) != 0 {
			return nil, promotionInvalid("首发配置包不支持后置动作")
		}
		validators = append(validators, edge.Validator)
	}
	return validators, nil
}

func (s *Service) normalizePromotionType(t *model.PromotionType) ([]model.TicketTypeField, error) {
	if !promotionTypeAllowed(t.Code) || strings.TrimSpace(t.Name) == "" || utf8.RuneCountInString(t.Name) > 100 ||
		t.DefaultSLAHours < 0 || t.DefaultSLAHours > 2147483647 || len(t.Fields) > 128 {
		return nil, promotionInvalid("工单类型超出可晋级范围")
	}
	var err error
	t.States, err = promotionJSON(t.States, "null")
	if err != nil {
		return nil, err
	}
	t.Transitions, err = promotionJSON(t.Transitions, "null")
	if err != nil {
		return nil, err
	}
	t.TransitionMeta, err = promotionJSON(t.TransitionMeta, "{}")
	if err != nil {
		return nil, err
	}
	if _, err := promotionTransitionMetadata(t.TransitionMeta); err != nil {
		return nil, err
	}
	t.Fields = append([]model.TicketTypeFieldInput{}, t.Fields...)
	for i := range t.Fields {
		f := &t.Fields[i]
		if !promotionCodePattern.MatchString(f.FieldKey) || strings.TrimSpace(f.FieldLabel) == "" ||
			utf8.RuneCountInString(f.FieldLabel) > 100 || utf8.RuneCountInString(f.ValidateRegex) > 200 || f.FieldType == "file" {
			return nil, promotionInvalid("字段身份、长度或类型超出可晋级范围")
		}
		if f.SortOrder < math.MinInt32 || f.SortOrder > math.MaxInt32 {
			return nil, promotionInvalid("字段 sort_order 超出 INT 范围")
		}
		f.FieldOptions, err = promotionJSON(f.FieldOptions, "[]")
		if err != nil {
			return nil, err
		}
		if err := validatePromotionFieldOptions(*f); err != nil {
			return nil, err
		}
		if (f.FieldType == "number" || f.FieldType == "rating") && bytes.Equal(f.FieldOptions, []byte("[]")) {
			f.FieldOptions = nil
		}
		f.FieldMeta, err = promotionJSON(f.FieldMeta, "{}")
		if err != nil {
			return nil, err
		}
		var meta promotionFieldMeta
		if err := jsonv2.Unmarshal(f.FieldMeta, &meta, jsonv2.RejectUnknownMembers(true)); err != nil {
			return nil, promotionInvalid("字段包含不能晋级的取数、数据或扩展")
		}
	}
	// Promotion carries the stored sort orders, including zero and ties.
	slices.SortStableFunc(t.Fields, func(a, b model.TicketTypeFieldInput) int {
		return cmp.Compare(a.SortOrder, b.SortOrder)
	})
	fields, err := validateFieldInputsWithSortDefaults(t.Fields, false)
	if err != nil {
		return nil, promotionInvalid("字段配置不符合工单校验")
	}
	candidates := make([]*model.TicketTypeField, len(fields))
	for i := range fields {
		field := fields[i]
		field.FieldID = int64(i + 1) // Validation only; the target later assigns identities.
		candidates[i] = &field
	}
	if _, err := s.validatedDefinitionSnapshot(promotionDraft(*t), candidates); err != nil {
		return nil, promotionInvalid("流程、人工动作或证据字段不符合定义校验")
	}
	if err := checkPromotionData(*t); err != nil {
		return nil, err
	}
	return fields, nil
}

func validatePromotionFieldOptions(field model.TicketTypeFieldInput) error {
	switch field.FieldType {
	case "select", "multi_select", "radio":
		var options []json.RawMessage
		if err := json.Unmarshal(field.FieldOptions, &options); err != nil {
			return promotionInvalid("选项须为编码或标签和值")
		}
		for _, option := range options {
			if len(option) != 0 && option[0] == '"' {
				continue
			}
			var display struct {
				Label string `json:"label"`
				Value string `json:"value"`
			}
			if err := jsonv2.Unmarshal(option, &display, jsonv2.RejectUnknownMembers(true)); err != nil || display.Value == "" {
				return promotionInvalid("选项须为编码或标签和值")
			}
		}
	default:
		if !bytes.Equal(field.FieldOptions, []byte("[]")) {
			return promotionInvalid("此字段类型的扩展选项不能晋级")
		}
	}
	return nil
}

func promotionDraft(t model.PromotionType) *model.TicketType {
	return &model.TicketType{Code: t.Code, Name: t.Name, Description: t.Description,
		States: t.States, Transitions: t.Transitions, TransitionMeta: t.TransitionMeta,
		DefaultSLAHours: t.DefaultSLAHours, HasCustomFields: len(t.Fields) > 0}
}

// Explicit selection is still required. Reject known credential and storage
// references in user-authored configuration before exporting or displaying it.
func checkPromotionData(value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	var data any
	if err := json.Unmarshal(raw, &data); err != nil {
		return promotionInvalid("配置不是有效 JSON")
	}
	if hasPromotionForbiddenValue(data) {
		return promotionInvalid("配置包含受保护的凭据或对象引用")
	}
	return nil
}

func hasPromotionForbiddenValue(value any) bool {
	switch value := value.(type) {
	case string:
		lower := strings.ToLower(value)
		if promotionObjectKeyPattern.MatchString(lower) {
			return true
		}
		for _, marker := range []string{"://", "/api/v1/files", "data:", "x-amz-", "-----begin ", "zpat_", "bearer ", "password=", "secret=", "access_key="} {
			if strings.Contains(lower, marker) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(value, hasPromotionForbiddenValue)
	case map[string]any:
		for key, child := range value {
			switch strings.ToLower(key) {
			case "password", "secret", "token", "authorization", "access_key", "secret_key", "object_key", "object_keys", "attachment", "attachments",
				"actor_id", "user_id", "username", "employee_no", "role_id", "created_by":
				return true
			}
			if hasPromotionForbiddenValue(child) {
				return true
			}
		}
	}
	return false
}

func normalizePromotionTemplate(t *model.PromotionTemplate) error {
	if !promotionCodePattern.MatchString(t.Code) || !promotionCodePattern.MatchString(t.OrgCode) ||
		strings.TrimSpace(t.Name) == "" || utf8.RuneCountInString(t.Name) > 200 ||
		t.DefaultPriority < 0 || t.DefaultPriority > 4 ||
		t.DefaultSLAMinutes != nil && (*t.DefaultSLAMinutes < 0 || *t.DefaultSLAMinutes > 2147483647) {
		return promotionInvalid("模板超出可晋级范围")
	}
	defaults, err := promotionJSON(t.DefaultFields, "{}")
	if err != nil {
		return err
	}
	if _, err := parsePromotionTemplateDefaults(defaults); err != nil {
		return err
	}
	t.DefaultFields = defaults
	return checkPromotionData(*t)
}

type promotionTemplateDefaults struct {
	Description string                     `json:"description"`
	CustomData  map[string]json.RawMessage `json:"custom_data"`
}

func parsePromotionTemplateDefaults(raw json.RawMessage) (promotionTemplateDefaults, error) {
	var defaults promotionTemplateDefaults
	if err := jsonv2.Unmarshal(raw, &defaults, jsonv2.RejectUnknownMembers(true)); err != nil {
		return defaults, promotionInvalid("模板默认值仅支持 description 与 custom_data")
	}
	return defaults, nil
}

func (s *Service) normalizePromotionBundle(bundle *model.PromotionBundle) (map[string][]model.TicketTypeField, error) {
	if bundle.Format != promotionFormat {
		return nil, promotionInvalid("不支持的配置包格式")
	}
	types := make([]string, 0, len(bundle.Types))
	templates := make([]string, 0, len(bundle.Templates))
	for _, t := range bundle.Types {
		types = append(types, t.Code)
	}
	for _, t := range bundle.Templates {
		templates = append(templates, t.Code)
	}
	if err := promotionSelection(types, templates); err != nil {
		return nil, err
	}

	bundle.Types = append([]model.PromotionType{}, bundle.Types...)
	bundle.Templates = append([]model.PromotionTemplate{}, bundle.Templates...)
	slices.SortFunc(bundle.Types, func(a, b model.PromotionType) int { return strings.Compare(a.Code, b.Code) })
	slices.SortFunc(bundle.Templates, func(a, b model.PromotionTemplate) int { return strings.Compare(a.Code, b.Code) })
	fields := make(map[string][]model.TicketTypeField, len(bundle.Types))
	for i := range bundle.Types {
		t := &bundle.Types[i]
		items, err := s.normalizePromotionType(t)
		if err != nil {
			return nil, err
		}
		fields[t.Code] = items
	}
	for i := range bundle.Templates {
		t := &bundle.Templates[i]
		if _, ok := fields[t.TypeCode]; !ok {
			return nil, promotionInvalid("模板必须显式关联同包类型")
		}
		if err := normalizePromotionTemplate(t); err != nil {
			return nil, err
		}
	}
	raw, err := json.Marshal(bundle)
	if err != nil {
		return nil, err
	}
	if len(raw) > model.TicketPromotionMaxBundle {
		return nil, promotionInvalid("配置包超过 2 MiB")
	}
	return fields, nil
}
