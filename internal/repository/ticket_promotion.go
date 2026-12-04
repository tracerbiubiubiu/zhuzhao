package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
)

func (r *TicketRepo) HasPromotionImportMenu(ctx context.Context, actor int64) (bool, error) {
	var allowed bool
	err := IAMDB(ctx, r.db).QueryRow(ctx, EffectiveRoleCTE()+`SELECT EXISTS (
		SELECT 1 FROM expanded e JOIN role_menus rm ON rm.role_id=e.id JOIN menus m ON m.id=rm.menu_id
		JOIN menu_apis a ON a.menu_id=m.id
		WHERE m.deleted_at IS NULL AND m.is_system AND m.menu_type=3 AND m.code='ticket_config_import_btn'
		AND m.permission='ticket:type:import' AND a.api_method='POST' AND a.api_path=$2)`,
		actor, model.TicketPromotionPath+"/apply").Scan(&allowed)
	return allowed, err
}

func (r *TicketRepo) PromotionTargetTx(ctx context.Context, tx pgx.Tx, deploymentID string) (string, error) {
	var target string
	err := tx.QueryRow(ctx, `SELECT ticket_definition_snapshot_hash(jsonb_build_array(
		'd05-deployment-target-v1', $1::text, target_id))
		FROM ticket_config_promotion_target`, deploymentID).Scan(&target)
	return target, err
}

type PromotionTemplateRow struct {
	ID, Version, OrgID int64
	model.PromotionTemplate
}

func (r *TicketRepo) PromotionTemplateTx(ctx context.Context, tx pgx.Tx, code string, lock bool) (*PromotionTemplateRow, error) {
	q := `SELECT t.id,t.version,t.org_id,t.code,t.type_code,o.code,t.name,COALESCE(t.default_priority,3),
		t.default_sla_minutes,COALESCE(t.default_fields,'{}'::jsonb)
		FROM ticket_templates t JOIN organizations o ON o.id=t.org_id WHERE t.code=$1 AND t.deleted_at IS NULL`
	if lock {
		q += " FOR UPDATE OF t"
	}
	var t PromotionTemplateRow
	err := tx.QueryRow(ctx, q, code).Scan(&t.ID, &t.Version, &t.OrgID, &t.Code, &t.TypeCode, &t.OrgCode, &t.Name,
		&t.DefaultPriority, &t.DefaultSLAMinutes, &t.DefaultFields)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &t, err
}

type PromotionOrg struct {
	ID          int64
	Path        string
	Fingerprint string
}

func (r *TicketRepo) PromotionOrgTx(ctx context.Context, tx pgx.Tx, code string, lock bool) (PromotionOrg, error) {
	// Lock the actual parent chain, then re-read it in a later READ COMMITTED
	// statement. Do not accept an intervening rename or reparent.
	const lineage = `WITH RECURSIVE lineage(id,parent_id) AS (
		SELECT id,parent_id FROM organizations WHERE code=$1 AND deleted_at IS NULL
		UNION SELECT o.id,o.parent_id FROM organizations o JOIN lineage l ON l.parent_id=o.id
	)`
	var ids []int64
	if lock {
		rows, err := tx.Query(ctx, lineage+` SELECT id FROM organizations WHERE id IN (SELECT id FROM lineage) ORDER BY id FOR SHARE`, code)
		if err != nil {
			return PromotionOrg{}, err
		}
		ids, err = pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return PromotionOrg{}, err
		}
	}
	q := lineage + ` SELECT o.id,o.path::text,
		ticket_definition_snapshot_hash((SELECT jsonb_agg(to_jsonb(a) ORDER BY id)
		    FROM organizations a WHERE id IN (SELECT id FROM lineage)))
		FROM organizations o WHERE o.code=$1 AND ` + OrgSourceActiveSQL("o")
	q += ` AND ($2::bigint[] IS NULL OR $2=ARRAY(SELECT id FROM lineage ORDER BY id))`
	var result PromotionOrg
	err := tx.QueryRow(ctx, q, code, ids).Scan(&result.ID, &result.Path, &result.Fingerprint)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, errcode.New(errcode.ErrConflict.Code, "组织引用缺失、停用或已漂移")
	}
	return result, err
}

func (r *TicketRepo) PromotionDictionaryTx(ctx context.Context, tx pgx.Tx, code string, lock bool) (model.PromotionReference, error) {
	result := model.PromotionReference{Kind: "dictionary", Code: code}
	if lock {
		// FOR UPDATE on the parent conflicts with the FK check for new items.
		var id int64
		err := tx.QueryRow(ctx, `SELECT id FROM dict_types WHERE code=$1 AND enabled FOR UPDATE`, code).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return result, errcode.New(errcode.ErrConflict.Code, "字典引用缺失或停用")
		}
		if err != nil {
			return result, err
		}
		// Updates and deletes of existing items are protected by their own row locks.
		if _, err = tx.Exec(ctx, `SELECT id FROM dict_items WHERE type_code=$1 ORDER BY id FOR SHARE`, code); err != nil {
			return result, err
		}
	}
	err := tx.QueryRow(ctx, `SELECT ticket_definition_snapshot_hash(jsonb_build_array(d.id,d.version,
			COALESCE((SELECT jsonb_agg(jsonb_build_array(id,version,code,label,sort_order,enabled) ORDER BY id)
				FROM dict_items WHERE type_code=d.code),'[]'::jsonb))),
		ARRAY(SELECT code FROM dict_items WHERE type_code=d.code AND enabled ORDER BY sort_order,id)
		FROM dict_types d WHERE d.code=$1 AND d.enabled`, code).Scan(&result.Fingerprint, &result.Options)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && len(result.Options) == 0 {
		return result, errcode.New(errcode.ErrConflict.Code, "字典引用缺失、停用或没有启用项")
	}
	return result, err
}

func (r *TicketRepo) WritePromotionDraftTx(ctx context.Context, tx pgx.Tx, t model.PromotionType, current *model.TicketType) error {
	if current == nil {
		var id int64
		err := tx.QueryRow(ctx, `INSERT INTO ticket_types(code,name,description,states,transitions,transition_meta,default_sla_hours,is_active)
			VALUES($1,$2,$3,$4,$5,$6,$7,FALSE) ON CONFLICT(code) DO NOTHING RETURNING id`,
			t.Code, t.Name, t.Description, t.States, t.Transitions, t.TransitionMeta, t.DefaultSLAHours).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errcode.ErrConcurrentModification
		}
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE ticket_types SET name=$2,description=$3,states=$4,transitions=$5,
		transition_meta=$6,default_sla_hours=$7 WHERE code=$1 AND id=$8 AND version=$9 AND NOT is_active`,
		t.Code, t.Name, t.Description, t.States, t.Transitions, t.TransitionMeta, t.DefaultSLAHours, current.ID, current.Version)
	if err == nil && tag.RowsAffected() != 1 {
		return errcode.ErrConcurrentModification
	}
	return err
}

func (r *TicketRepo) WritePromotionTemplateTx(ctx context.Context, tx pgx.Tx, t model.PromotionTemplate, old *PromotionTemplateRow, org PromotionOrg, actor int64) error {
	if old == nil {
		var id int64
		err := tx.QueryRow(ctx, `INSERT INTO ticket_templates(code,type_code,org_id,org_path,name,default_priority,default_fields,default_sla_minutes,created_by)
			VALUES($1,$2,$3,$4::ltree,$5,$6,$7,$8,$9) ON CONFLICT (code) WHERE deleted_at IS NULL DO NOTHING RETURNING id`,
			t.Code, t.TypeCode, org.ID, org.Path, t.Name, t.DefaultPriority, t.DefaultFields, t.DefaultSLAMinutes, actor).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return errcode.ErrConcurrentModification
		}
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE ticket_templates SET name=$2,default_priority=$3,default_fields=$4,
		default_sla_minutes=$5,version=version+1,updated_at=now() WHERE id=$1 AND version=$6 AND deleted_at IS NULL`,
		old.ID, t.Name, t.DefaultPriority, t.DefaultFields, t.DefaultSLAMinutes, old.Version)
	if err == nil && tag.RowsAffected() != 1 {
		return errcode.ErrConcurrentModification
	}
	return err
}

func (r *TicketRepo) LockPromotionOperation(ctx context.Context, tx pgx.Tx, actor int64, operation string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(591815185,hashtext($1::bigint::text || ':' || $2::text))`, actor, operation)
	return err
}

func (r *TicketRepo) PromotionReceiptTx(ctx context.Context, tx pgx.Tx, actor int64, operation, hash string) (*model.PromotionReceipt, error) {
	var receipt model.PromotionReceipt
	var stored string
	err := tx.QueryRow(ctx, `SELECT request_hash,receipt FROM ticket_config_promotion_receipts WHERE actor_id=$1 AND operation_id=$2`,
		actor, operation).Scan(&stored, &receipt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err == nil && stored != hash {
		return nil, errcode.ErrConcurrentModification
	}
	return &receipt, err
}

func (r *TicketRepo) RecordPromotionTx(ctx context.Context, tx pgx.Tx, actor int64, hash string, receipt model.PromotionReceipt) error {
	_, err := tx.Exec(ctx, `INSERT INTO ticket_config_promotion_receipts(actor_id,operation_id,request_hash,receipt) VALUES($1,$2,$3,$4)`,
		actor, receipt.OperationID, hash, receipt)
	return err
}
