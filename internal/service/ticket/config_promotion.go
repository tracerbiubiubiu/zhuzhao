package ticket

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"github.com/expr-lang/expr/ast"
	"github.com/expr-lang/expr/parser"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/tracerbiubiubiu/zhuzhao/internal/middleware"
	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
)

// SetPromotionDeploymentID takes the stable deployment UUID during Core assembly.
func (s *Service) SetPromotionDeploymentID(value string) {
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil || id.String() != value {
		value = ""
	}
	s.promotionDeploymentID = value
}

func (s *Service) promotionTarget(ctx context.Context, tx pgx.Tx) (string, error) {
	if s.promotionDeploymentID == "" {
		return "", errcode.New(errcode.ErrServiceUnavailable.Code, "工单配置晋级的部署标识缺失或无效")
	}
	return s.ticketRepo.PromotionTargetTx(ctx, tx, s.promotionDeploymentID)
}

func (s *Service) withPromotion(ctx context.Context, actor int64, method, action string, run func(context.Context, pgx.Tx) error) error {
	writing := action == "apply"
	mode := pgx.ReadOnly
	if writing {
		mode = pgx.ReadWrite
	}
	return s.withDefinitionHTTPTransaction(ctx, actor, method, model.TicketPromotionPath+"/"+action, mode,
		func(ctx context.Context, tx pgx.Tx, purpose middleware.IAMRequestPurpose) error {
			if purpose.SessionEpoch == nil || purpose.PATID != 0 {
				return errcode.ErrNoPermission
			}
			var allowed bool
			var err error
			if writing {
				allowed, err = s.ticketRepo.HasPromotionImportMenu(ctx, actor)
			} else {
				allowed, err = s.ticketRepo.HasDefinitionConfigMenu(ctx, actor, false)
			}
			if err != nil {
				return err
			}
			if !allowed {
				return errcode.ErrNoPermission
			}
			return run(ctx, tx)
		})
}

func (s *Service) InspectPromotion(ctx context.Context, actor int64, types, templates []string, review bool) (model.PromotionInspection, error) {
	var result model.PromotionInspection
	action := "export"
	if review {
		action = "review"
	}
	err := s.withPromotion(ctx, actor, "GET", action, func(ctx context.Context, tx pgx.Tx) error {
		if err := promotionSelection(types, templates); err != nil {
			return err
		}
		result.Bundle.Format = promotionFormat
		for _, code := range types {
			current, err := s.ticketRepo.GetTicketType(ctx, code)
			if err != nil {
				return err
			}
			if current.CurrentPublishedVersion == nil {
				return promotionConflict("所选类型没有正式定义")
			}
			snapshot, ref, err := s.ticketRepo.BoundTicketDefinition(ctx, code, current.CurrentPublishedVersion)
			if err != nil {
				return err
			}
			result.Bundle.Types = append(result.Bundle.Types, promotionTypeFrom(&snapshot.Type, snapshot.Fields))
			result.Types = append(result.Types, model.PromotionTypeState{Code: code, Active: current.IsActive, Definition: ref})
		}
		for _, code := range templates {
			row, err := s.ticketRepo.PromotionTemplateTx(ctx, tx, code, false)
			if err != nil {
				return err
			}
			if row == nil {
				return errcode.ErrNotFound
			}
			result.Bundle.Templates = append(result.Bundle.Templates, row.PromotionTemplate)
		}
		fields, err := s.normalizePromotionBundle(&result.Bundle)
		if err != nil {
			return err
		}
		result.References, _, err = s.promotionReferences(ctx, tx, result.Bundle, fields, false)
		return err
	})
	return result, err
}

func (s *Service) PreviewPromotion(ctx context.Context, actor int64, bundle model.PromotionBundle) (model.PromotionPlan, error) {
	var result model.PromotionPlan
	err := s.withPromotion(ctx, actor, "POST", "plan", func(ctx context.Context, tx pgx.Tx) error {
		state, err := s.preparePromotion(ctx, tx, &bundle, false)
		if err != nil {
			return err
		}
		result = state.plan
		return nil
	})
	return result, err
}

func (s *Service) ApplyPromotion(ctx context.Context, actor int64, operation string, req model.PromotionApplyRequest) (*model.PromotionReceipt, error) {
	var receipt *model.PromotionReceipt
	err := s.withPromotion(ctx, actor, "POST", "apply", func(ctx context.Context, tx pgx.Tx) error {
		if !validDefinitionOperationID(operation) || !promotionDigestPattern.MatchString(req.PlanSHA256) ||
			!promotionDigestPattern.MatchString(req.BundleSHA256) || !promotionDigestPattern.MatchString(req.Target) ||
			req.ChangeRef != "" && !promotionChangeRefPattern.MatchString(req.ChangeRef) {
			return promotionInvalid("确认参数、原操作号或变更编号无效")
		}
		fields, err := s.normalizePromotionBundle(&req.Bundle)
		if err != nil {
			return err
		}
		bundleHash, err := definitionFingerprint(req.Bundle)
		if err != nil {
			return err
		}
		target, err := s.promotionTarget(ctx, tx)
		if err != nil {
			return err
		}
		if target != req.Target || bundleHash != req.BundleSHA256 {
			return promotionConflict("目标或配置包摘要与确认不符")
		}
		requestHash, err := definitionFingerprint(req)
		if err != nil {
			return err
		}
		if err := s.ticketRepo.LockPromotionOperation(ctx, tx, actor, operation); err != nil {
			return err
		}
		receipt, err = s.ticketRepo.PromotionReceiptTx(ctx, tx, actor, operation, requestHash)
		if err != nil || receipt != nil {
			return err
		}
		state, err := s.readPromotion(ctx, tx, req.Bundle, fields, target, bundleHash, true)
		if err != nil {
			return err
		}
		if state.plan.PlanSHA256 != req.PlanSHA256 {
			return promotionConflict("目标配置、计划或依赖已漂移")
		}
		results, err := s.writePromotion(ctx, tx, actor, req.Bundle, state)
		if err != nil {
			return err
		}
		receipt = &model.PromotionReceipt{OperationID: operation, Target: target, BundleSHA256: bundleHash, PlanSHA256: req.PlanSHA256,
			ChangeRef: req.ChangeRef, Results: results}
		return s.ticketRepo.RecordPromotionTx(ctx, tx, actor, requestHash, *receipt)
	})
	if err != nil {
		return nil, err
	}
	return receipt, nil
}

type promotionState struct {
	plan      model.PromotionPlan
	types     map[string]*model.TicketType
	templates map[string]*repository.PromotionTemplateRow
	fields    map[string][]model.TicketTypeField
	orgs      map[string]repository.PromotionOrg
}

func (s *Service) preparePromotion(ctx context.Context, tx pgx.Tx, bundle *model.PromotionBundle, lock bool) (promotionState, error) {
	fields, err := s.normalizePromotionBundle(bundle)
	if err != nil {
		return promotionState{}, err
	}
	target, err := s.promotionTarget(ctx, tx)
	if err != nil {
		return promotionState{}, err
	}
	hash, err := definitionFingerprint(*bundle)
	if err != nil {
		return promotionState{}, err
	}
	return s.readPromotion(ctx, tx, *bundle, fields, target, hash, lock)
}

func (s *Service) readPromotion(ctx context.Context, tx pgx.Tx, bundle model.PromotionBundle, fields map[string][]model.TicketTypeField, target, hash string, lock bool) (promotionState, error) {
	state := promotionState{plan: model.PromotionPlan{Target: target, BundleSHA256: hash},
		types: make(map[string]*model.TicketType), templates: make(map[string]*repository.PromotionTemplateRow), fields: fields}
	// Sorted type rows precede template rows and live references, as in create.
	for _, wanted := range bundle.Types {
		change, current, err := s.promotionTypeChange(ctx, tx, wanted, fields[wanted.Code], lock)
		if err != nil {
			return state, err
		}
		state.types[wanted.Code] = current
		state.plan.Changes = append(state.plan.Changes, change)
	}
	for _, wanted := range bundle.Templates {
		current, err := s.ticketRepo.PromotionTemplateTx(ctx, tx, wanted.Code, lock)
		if err != nil {
			return state, err
		}
		var old *model.PromotionTemplate
		if current != nil {
			if current.OrgCode != wanted.OrgCode || current.TypeCode != wanted.TypeCode {
				return state, promotionConflict("目标模板的组织或类型绑定不同")
			}
			copy := current.PromotionTemplate
			if err := normalizePromotionTemplate(&copy); err != nil {
				return state, err
			}
			old = &copy
		}
		change, err := promotionDiff(model.PromotionEntity{Kind: "template", Code: wanted.Code}, old, wanted, current)
		if err != nil {
			return state, err
		}
		state.templates[wanted.Code] = current
		state.plan.Changes = append(state.plan.Changes, change)
	}
	var err error
	state.plan.References, state.orgs, err = s.promotionReferences(ctx, tx, bundle, fields, lock)
	if err != nil {
		return state, err
	}
	for _, item := range state.templates {
		if item != nil && state.orgs[item.OrgCode].ID != item.OrgID {
			return state, promotionConflict("目标模板组织身份已变化")
		}
	}
	state.plan.PlanSHA256, err = state.plan.ConfirmationDigest()
	return state, err
}

func (s *Service) promotionTypeChange(ctx context.Context, tx pgx.Tx, wanted model.PromotionType, fields []model.TicketTypeField, lock bool) (model.PromotionChange, *model.TicketType, error) {
	entity := model.PromotionEntity{Kind: "type", Code: wanted.Code}
	var current *model.TicketType
	var err error
	if lock {
		// GetTicketType after locking also includes local read policy for the
		// baseline. Those values are hashed, never included in the bundle.
		if _, err := s.ticketRepo.LockTicketTypeForUpdateTx(ctx, tx, wanted.Code); err != nil {
			if errors.Is(err, errcode.ErrTicketTypeNotFound) {
				result, err := promotionDiff[model.PromotionType](entity, nil, wanted, nil)
				return result, nil, err
			}
			return model.PromotionChange{}, nil, err
		}
	}
	current, err = s.ticketRepo.GetTicketType(ctx, wanted.Code)
	if errors.Is(err, errcode.ErrTicketTypeNotFound) {
		result, err := promotionDiff[model.PromotionType](entity, nil, wanted, nil)
		return result, nil, err
	}
	if err != nil {
		return model.PromotionChange{}, nil, err
	}
	if current.IsActive {
		return model.PromotionChange{}, nil, promotionConflict("目标类型仍在接单")
	}
	if lock {
		err = s.ticketRepo.RequireNoInFlightTicketsTx(ctx, tx, wanted.Code)
	} else {
		var exists bool
		exists, err = s.ticketRepo.HasInFlightTickets(ctx, tx, wanted.Code)
		if err == nil && exists {
			err = promotionConflict("同类型存在在途工单")
		}
	}
	if err != nil {
		return model.PromotionChange{}, nil, err
	}
	oldFields, err := s.ticketRepo.ListTicketTypeFieldsTx(ctx, tx, wanted.Code)
	if err != nil {
		return model.PromotionChange{}, nil, err
	}
	if err := checkFieldLock(oldFields, fields); err != nil {
		return model.PromotionChange{}, nil, promotionInvalid("导入不得删除、改名或改型既有字段")
	}
	draft := promotionTypeFrom(current, oldFields)
	if _, err := s.normalizePromotionType(&draft); err != nil {
		return model.PromotionChange{}, nil, err
	}
	var published *model.PromotionType
	var formal *model.TicketDefinitionRef
	if current.CurrentPublishedVersion != nil {
		snap, ref, err := s.ticketRepo.BoundTicketDefinition(ctx, wanted.Code, current.CurrentPublishedVersion)
		if err != nil {
			return model.PromotionChange{}, nil, err
		}
		value := promotionTypeFrom(&snap.Type, snap.Fields)
		if _, err := s.normalizePromotionType(&value); err != nil {
			return model.PromotionChange{}, nil, err
		}
		published = &value
		formal = ref
	}
	baseline := struct {
		Type   *model.TicketType
		Fields []*model.TicketTypeField
		Formal *model.TicketDefinitionRef
	}{current, oldFields, formal}
	draftChange, err := promotionDiff(entity, &draft, wanted, baseline)
	if err != nil {
		return model.PromotionChange{}, nil, err
	}
	result, err := promotionDiff(entity, published, wanted, baseline)
	if err != nil {
		return model.PromotionChange{}, nil, err
	}
	for _, diff := range draftChange.Differences {
		diff.Field = "draft." + diff.Field
		result.Differences = append(result.Differences, diff)
	}
	result.Current = &model.PromotionTypeState{Code: current.Code, Active: current.IsActive, Definition: formal}
	if formal == nil {
		result.Action = "publish"
	} else if len(result.Differences) > 0 {
		result.Action = "update"
	}
	return result, current, nil
}

func promotionDiff[T any](entity model.PromotionEntity, before *T, after T, baseline any) (model.PromotionChange, error) {
	out := model.PromotionChange{PromotionEntity: entity, Action: "unchanged", Differences: []model.PromotionDifference{}}
	var err error
	out.Baseline, err = definitionFingerprint(baseline)
	if err != nil {
		return out, err
	}
	from, err := promotionObject(before)
	if err != nil {
		return out, err
	}
	to, err := promotionObject(after)
	if err != nil {
		return out, err
	}
	for _, key := range slices.Sorted(maps.Keys(to)) {
		if !sameJSONConfig(from[key], to[key]) {
			out.Differences = append(out.Differences, model.PromotionDifference{Field: key, Before: from[key], After: to[key]})
		}
	}
	if before == nil {
		out.Action = "create"
	} else if len(out.Differences) > 0 {
		out.Action = "update"
	}
	return out, nil
}

func promotionObject(input any) (map[string]json.RawMessage, error) {
	raw, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	var out map[string]json.RawMessage
	err = json.Unmarshal(raw, &out)
	return out, err
}

func (s *Service) writePromotion(ctx context.Context, tx pgx.Tx, actor int64, bundle model.PromotionBundle, state promotionState) ([]model.PromotionResult, error) {
	for i, wanted := range bundle.Types {
		if state.plan.Changes[i].Action != "unchanged" {
			if err := s.writePromotionType(ctx, tx, actor, wanted, state.types[wanted.Code], state.fields[wanted.Code]); err != nil {
				return nil, err
			}
		}
	}
	for i, wanted := range bundle.Templates {
		if state.plan.Changes[len(bundle.Types)+i].Action != "unchanged" {
			if err := s.ticketRepo.WritePromotionTemplateTx(ctx, tx, wanted, state.templates[wanted.Code], state.orgs[wanted.OrgCode], actor); err != nil {
				return nil, err
			}
		}
	}
	// Read back under the held locks. Both audit hashes use the same baseline
	// shape, including target identities, so an unchanged entity has equal hashes.
	after, err := s.readPromotion(ctx, tx, bundle, state.fields, state.plan.Target, state.plan.BundleSHA256, false)
	if err != nil {
		return nil, err
	}
	results := make([]model.PromotionResult, 0, len(state.plan.Changes))
	for i, before := range state.plan.Changes {
		current := after.plan.Changes[i]
		if current.Action != "unchanged" {
			return nil, errors.New("stored promotion configuration disagrees with the confirmed plan")
		}
		results = append(results, model.PromotionResult{PromotionEntity: before.PromotionEntity,
			BeforeSHA256: before.Baseline, AfterSHA256: current.Baseline, Changed: before.Action != "unchanged"})
	}
	return results, nil
}

func (s *Service) writePromotionType(ctx context.Context, tx pgx.Tx, actor int64, wanted model.PromotionType, old *model.TicketType, fields []model.TicketTypeField) error {
	if err := s.ticketRepo.WritePromotionDraftTx(ctx, tx, wanted, old); err != nil {
		return err
	}
	if err := s.ticketRepo.ReplaceTypeFieldsTx(ctx, tx, wanted.Code, fields, nil); err != nil {
		return err
	}
	current, err := s.ticketRepo.GetTicketType(ctx, wanted.Code)
	if err != nil {
		return err
	}
	written, err := s.ticketRepo.ListTicketTypeFieldsTx(ctx, tx, wanted.Code)
	if err != nil {
		return err
	}
	snapshot, err := s.validatedDefinitionSnapshot(current, written)
	if err != nil {
		return err
	}
	hash, err := s.ticketRepo.DefinitionSnapshotHashTx(ctx, tx, snapshot)
	if err != nil {
		return err
	}
	version := int64(1)
	if current.CurrentPublishedVersion != nil {
		_, prior, err := s.ticketRepo.BoundTicketDefinition(ctx, wanted.Code, current.CurrentPublishedVersion)
		if err != nil {
			return err
		}
		if prior.DefinitionHash == hash {
			return nil
		}
		version = prior.DefinitionVersion + 1
	}
	def := &model.TicketTypeDefinition{TypeCode: wanted.Code, DefinitionVersion: version, DefinitionHash: hash,
		SchemaFormatVersion: 1, Snapshot: snapshot, SourceDraftRevision: current.Version, PublishedBy: &actor}
	return s.ticketRepo.AppendInactivePromotionDefinitionTx(ctx, tx, def)
}

type promotionExpressions struct {
	dictionaries map[string][]string
	invalid      bool
}

func (p *promotionExpressions) add(expressions ...string) error {
	for _, expr := range expressions {
		if expr == "" {
			continue
		}
		tree, err := parser.Parse(expr)
		if err != nil {
			return promotionInvalid("配置表达式有语法错误")
		}
		ast.Walk(&tree.Node, p)
	}
	if p.invalid {
		return promotionInvalid("字典引用必须使用固定字典编码")
	}
	return nil
}

func (p *promotionExpressions) Visit(node *ast.Node) {
	call, ok := (*node).(*ast.CallNode)
	if !ok {
		return
	}
	callee, ok := call.Callee.(*ast.IdentifierNode)
	if !ok || callee.Value != "lookup_dict" {
		return
	}
	if len(call.Arguments) == 2 {
		if name, ok := call.Arguments[0].(*ast.StringNode); ok && promotionCodePattern.MatchString(name.Value) {
			keys := p.dictionaries[name.Value]
			if item, ok := call.Arguments[1].(*ast.StringNode); ok {
				keys = append(keys, item.Value)
			}
			p.dictionaries[name.Value] = keys
			return
		}
	}
	p.invalid = true
}

func (s *Service) promotionReferences(ctx context.Context, tx pgx.Tx, bundle model.PromotionBundle, fields map[string][]model.TicketTypeField, lock bool) ([]model.PromotionReference, map[string]repository.PromotionOrg, error) {
	orgs := make(map[string]repository.PromotionOrg)
	refs := []model.PromotionReference{}
	for _, t := range bundle.Templates {
		orgs[t.OrgCode] = repository.PromotionOrg{}
	}
	for _, code := range slices.Sorted(maps.Keys(orgs)) {
		org, err := s.ticketRepo.PromotionOrgTx(ctx, tx, code, lock)
		if err != nil {
			return nil, nil, err
		}
		orgs[code] = org
		refs = append(refs, model.PromotionReference{Kind: "organization", Code: code, Fingerprint: org.Fingerprint})
	}
	expressions := promotionExpressions{dictionaries: make(map[string][]string)}
	for _, t := range bundle.Types {
		for _, f := range fields[t.Code] {
			switch f.FieldType {
			case "select", "multi_select", "radio":
				if code, ok := dictOptionReference(f.FieldOptions); ok {
					if _, exists := expressions.dictionaries[code]; !exists {
						expressions.dictionaries[code] = nil
					}
				}
			}
			if err := expressions.add(formulaOf(f.FieldMeta), visibleWhenOf(f.FieldMeta)); err != nil {
				return nil, nil, err
			}
		}
		validators, err := promotionTransitionMetadata(t.TransitionMeta)
		if err != nil {
			return nil, nil, err
		}
		if err := expressions.add(validators...); err != nil {
			return nil, nil, err
		}
	}
	for _, code := range slices.Sorted(maps.Keys(expressions.dictionaries)) {
		ref, err := s.ticketRepo.PromotionDictionaryTx(ctx, tx, code, lock)
		if err != nil {
			return nil, nil, err
		}
		for _, key := range expressions.dictionaries[code] {
			if !slices.Contains(ref.Options, key) {
				return nil, nil, promotionConflict("配置引用了缺失或停用的字典项")
			}
		}
		if err := checkPromotionData(ref.Options); err != nil {
			return nil, nil, err
		}
		refs = append(refs, ref)
	}
	for _, t := range bundle.Templates {
		if err := s.validatePromotionTemplateDefaults(ctx, tx, t, fields[t.TypeCode]); err != nil {
			return nil, nil, err
		}
	}
	return refs, orgs, nil
}

func (s *Service) validatePromotionTemplateDefaults(ctx context.Context, tx pgx.Tx, t model.PromotionTemplate, fields []model.TicketTypeField) error {
	defaults, err := parsePromotionTemplateDefaults(t.DefaultFields)
	if err != nil {
		return err
	}
	keys := make(map[string]bool, len(fields))
	snapshot := make([]*model.TicketTypeField, len(fields))
	for i := range fields {
		f := fields[i]
		keys[f.FieldKey] = formulaOf(f.FieldMeta) == ""
		f.Required = false // Templates may provide only some of the required fields.
		snapshot[i] = &f
	}
	for key := range defaults.CustomData {
		if !keys[key] {
			return promotionInvalid("模板默认值引用未知或计算字段")
		}
	}
	if len(defaults.CustomData) == 0 {
		return nil
	}
	raw, err := json.Marshal(defaults.CustomData)
	if err != nil {
		return err
	}
	if _, err := s.validateCustomData(ctx, tx, t.TypeCode, raw, nil, snapshot); err != nil {
		return promotionInvalid("模板默认值不符合目标字段或字典校验")
	}
	return nil
}
