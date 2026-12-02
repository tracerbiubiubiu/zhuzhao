package repository

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
)

const RiskAssociateCommand = "associate"

const associationRiskScope = ` FROM risk_items ri
 JOIN organizations go ON go.id=ri.org_id
 LEFT JOIN organizations ao ON ao.id=ri.affected_org_id `

// Lock the union of requested and receipted risks once, even on a conflicting
// replay. Commands that also need family/source locks take those before risk locks;
// this command only reads those facts after locking the risk rows.
func LockAssociationRisksTx(ctx context.Context, tx pgx.Tx, ids []int64) error {
	expected := orderedAssociationIDs(ids)
	rows, err := tx.Query(ctx, `SELECT id FROM risk_items WHERE id=ANY($1) ORDER BY id FOR UPDATE`, expected)
	if err != nil {
		return err
	}
	locked, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return err
	}
	if !slices.Equal(locked, expected) {
		return ErrRiskNotFound
	}
	return nil
}

func orderedAssociationIDs(ids []int64) []int64 {
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	return slices.Compact(sorted)
}

// Check visibility across the whole set before returning any L3 decision.
// A collision with an earlier ordinary assess retains that receipt's owner right.
func AuthorizeAssociationRisks(ctx context.Context, q IAMDBTX, ids []int64, actor, assessOwnerID int64) error {
	return authorizeAssociationRisks(ctx, q, ids, actor, assessOwnerID, nil)
}

// AuthorizeAssociationRisksAt uses the caller's post-lock PG decision time.
func AuthorizeAssociationRisksAt(ctx context.Context, q IAMDBTX, ids []int64, actor, assessOwnerID int64, at time.Time) error {
	return authorizeAssociationRisks(ctx, q, ids, actor, assessOwnerID, &at)
}

func authorizeAssociationRisks(ctx context.Context, q IAMDBTX, ids []int64, actor, assessOwnerID int64, at *time.Time) error {
	ids = orderedAssociationIDs(ids)
	const instant = "COALESCE($4::timestamptz, NOW())"
	var visible int
	var managed bool
	err := q.QueryRow(ctx, `SELECT count(*), COALESCE(bool_and(`+riskManagePredicateAt("$2", instant)+`
 OR (ri.id=$3 AND COALESCE(ri.owner_user_id=$2,false))),false)`+associationRiskScope+
		`WHERE ri.id=ANY($1) AND `+riskVisiblePredicateAt("$2", instant), ids, actor, assessOwnerID, at).Scan(&visible, &managed)
	if err != nil {
		return err
	}
	if visible != len(ids) {
		return ErrRiskNotFound
	}
	if !managed {
		return errcode.ErrNoPermission
	}
	return nil
}

// Feed provenance comes from the same applied watermark as Detail. A missing
// mirror only qualifies as manual when the server's creation event proves it.
func AssociationEligibleTx(ctx context.Context, tx pgx.Tx, low, high int64) (bool, error) {
	rows, err := tx.Query(ctx, `SELECT f.fingerprint_scope,f.canonical_key_hash,f.key_schema_version,
 COALESCE(current_source.source_ref,''), f.fingerprint_scope='manual' AND EXISTS (
   SELECT 1 FROM risk_events e WHERE e.risk_id=ri.id AND e.event_kind='created'
     AND e.aggregate_revision=1 AND e.ordinal=0 AND e.payload->>'origin'='manual')
 FROM risk_items ri JOIN risk_families f ON f.id=ri.family_id `+riskCurrentSourceJoin+`
 WHERE ri.id IN ($1,$2) ORDER BY ri.id`, low, high)
	if err != nil {
		return false, err
	}
	facts, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (associationIdentity, error) {
		var f associationIdentity
		err := row.Scan(&f.fingerprint.scope, &f.fingerprint.hash, &f.fingerprint.version, &f.source, &f.manual)
		return f, err
	})
	if err != nil {
		return false, err
	}
	return len(facts) == 2 && facts[0].distinctFrom(facts[1]), nil
}

func RecordRiskAssociationTx(ctx context.Context, tx pgx.Tx, low, high, actor int64, op string) error {
	_, err := tx.Exec(ctx, `INSERT INTO risk_associations(low_id,high_id,created_by) VALUES($1,$2,$3)
 ON CONFLICT (low_id,high_id) DO NOTHING`, low, high, actor)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE risk_operations SET result_status='confirmed',result_risk_id=$3,association_peer_id=$4
 WHERE actor_id=$1 AND operation_id=$2`, actor, op, low, high)
	return err
}

// One statement gives the anchor check, visible count and page the same snapshot.
// The left join preserves an empty page, including one beyond the visible total.
func ListRiskAssociations(ctx context.Context, q IAMDBTX, id, actor int64, page, size int) (*model.RiskAssociationList, error) {
	visible := riskVisiblePredicate("$2")
	rows, err := q.Query(ctx, `WITH anchor AS (
 SELECT ri.id `+associationRiskScope+` WHERE ri.id=$1 AND `+visible+`),
 peers AS (SELECT a.high_id AS id FROM anchor JOIN risk_associations a ON a.low_id=anchor.id
 UNION ALL SELECT a.low_id FROM anchor JOIN risk_associations a ON a.high_id=anchor.id),
 readable AS (SELECT ri.id,ri.human_key,ri.title `+associationRiskScope+`
 JOIN peers ON peers.id=ri.id WHERE `+visible+`)
 SELECT (SELECT count(*) FROM readable),p.id,p.human_key,p.title FROM anchor
 LEFT JOIN (SELECT * FROM readable ORDER BY id LIMIT $3 OFFSET $4) p ON true ORDER BY p.id`, id, actor, size, (page-1)*size)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := model.RiskAssociationList{Items: []model.RiskAssociationPeer{}, Page: page, PageSize: size}
	found := false
	for rows.Next() {
		found = true
		var peerID *int64
		var key, title *string
		if err := rows.Scan(&out.Total, &peerID, &key, &title); err != nil {
			return nil, err
		}
		if peerID != nil {
			out.Items = append(out.Items, model.RiskAssociationPeer{ID: *peerID, HumanKey: *key, Title: *title})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !found {
		return nil, ErrRiskNotFound
	}
	return &out, nil
}

// AssociationNumberConflict is used by commands that own separate receipt
// projections but reserve operation IDs in the common risk_operations table.
func AssociationNumberConflict(ctx context.Context, tx pgx.Tx, actor int64, operationID string, conflict error) error {
	row, err := GetOperationTx(ctx, tx, actor, operationID)
	if err != nil {
		return err
	}
	ids, err := row.AssociationIDs()
	if err == nil {
		err = AuthorizeAssociationRisks(ctx, tx, ids, actor, 0)
	}
	if errors.Is(err, ErrRiskNotFound) || errors.Is(err, errcode.ErrNoPermission) {
		return errcode.ErrNotFound
	}
	if err != nil {
		return err
	}
	return conflict
}

func (r *RiskOperationRow) AssociationIDs() ([]int64, error) {
	if r.ResultRiskID == nil || r.AssociationPeerID == nil {
		return nil, ErrRiskNotFound
	}
	return []int64{*r.ResultRiskID, *r.AssociationPeerID}, nil
}

func AssociationPATActiveAt(ctx context.Context, tx pgx.Tx, patID, actor int64, at time.Time) (bool, error) {
	return TxBool(ctx, tx, `SELECT EXISTS (
  SELECT 1 FROM personal_access_tokens pat JOIN users u ON u.id=pat.user_id
  WHERE pat.id=$1 AND u.id=$2 AND u.status=1 AND u.deleted_at IS NULL
    AND pat.revoked_at IS NULL AND (pat.expires_at IS NULL OR pat.expires_at > $3))`, patID, actor, at)
}

// Supply EffectiveRoleCTE with memberships already qualified at the decision
// time. Their expiry is projected as NULL so its default transaction-time
// comparison cannot supply a second clock. IAM owns the remaining role rules.
func AssociationRolesAt(ctx context.Context, tx pgx.Tx, actor int64, at time.Time) ([]string, error) {
	rows, err := tx.Query(ctx, `WITH user_orgs AS (
   SELECT m.user_id,m.org_id,NULL::timestamptz AS expires_at
   FROM user_orgs m WHERE m.user_id=$1 AND (m.expires_at IS NULL OR m.expires_at > $2)
 )
 SELECT code FROM (`+EffectiveRoleCTE()+`
   SELECT code FROM roles WHERE id IN (SELECT id FROM expanded)
 ) effective ORDER BY code`, actor, at)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
