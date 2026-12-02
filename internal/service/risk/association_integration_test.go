//go:build integration

package risk_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/casbin/casbin/v3"
	casbinmodel "github.com/casbin/casbin/v3/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tracerbiubiubiu/zhuzhao/internal/handler"
	"github.com/tracerbiubiubiu/zhuzhao/internal/middleware"
	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
	"github.com/tracerbiubiubiu/zhuzhao/internal/service"
	"github.com/tracerbiubiubiu/zhuzhao/internal/service/risk"
)

const associationPath = "/api/v1/risk-items/associate"
const assessmentPath = "/api/v1/risk-items/assess"

func associationRouter(t *testing.T) (*gin.Engine, string, int64, int64) {
	t.Helper()
	ctx := t.Context()
	role, actor := seedCasbinRole(t, associationPath, assessmentPath)
	var pat int64
	require.NoError(t, testPool.QueryRow(ctx, `INSERT INTO personal_access_tokens(user_id,name,secret_hash)VALUES($1,'associate fixture',$2)RETURNING id`, actor, fmt.Sprintf("%064x", time.Now().UnixNano())).Scan(&pat))
	m, err := casbinmodel.NewModelFromFile("../../../configs/casbin_model.conf")
	require.NoError(t, err)
	enforcer, err := casbin.NewSyncedEnforcer(m)
	require.NoError(t, err)
	_, err = enforcer.AddPolicy("role::"+role, associationPath, "POST")
	require.NoError(t, err)
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("userID", actor); c.Set("pat_id", pat); c.Next() })
	rbac := service.NewRBACService(repository.NewRoleRepo(testPool), repository.NewUserRepo(testPool), repository.NewMenuRepo(testPool), enforcer)
	r.Use(middleware.CasbinAuth(enforcer, rbac, nil))

	return r, role, actor, pat
}

// Capture only the admission facts minted by the real middleware. Each
// service invocation (including concurrent retries) then runs its own guard.
func associationAdmission(t *testing.T) (context.Context, int64) {
	t.Helper()
	r, _, actor, _ := associationRouter(t)
	var ctx context.Context
	r.POST(associationPath, func(c *gin.Context) { ctx = c.Request.Context() })
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, associationPath, nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.NotNil(t, ctx)
	return ctx, actor
}

func associationFeedRisk(t *testing.T, source string) int64 {
	t.Helper()
	obs := baseObservation(uniqueSuffix(), "association", "1")
	obs.SourceRef = source
	obs.SourceItemKey = "pair-" + uniqueSuffix()
	obs.EvidenceRefs = []model.RiskEvidenceRef{{Provider: "synthetic", ExternalID: "association-evidence"}}
	result, err := newService().ReportFromSource(t.Context(), model.RiskReportRequest{Observations: []model.FindingObservationV1{obs}}, source)
	require.NoError(t, err)
	require.NotNil(t, result.Items[0].RiskRef)
	return result.Items[0].RiskRef.ID
}

func TestRiskAssociationConcurrentAndOriginalFacts(t *testing.T) {
	f := newOwnerWorkflowFixture(t)
	svc := newService()
	ctx, actor := associationAdmission(t)
	a, b := f.riskID, associationFeedRisk(t, seedBasisSource(t))
	request := model.RiskAssociationRequest{ID: a, PeerID: b, OperationID: "associate-" + uniqueSuffix()}
	before := f.snapshot()
	feedFacts := func() string {
		var out string
		require.NoError(t, testPool.QueryRow(ctx, `SELECT jsonb_build_array(to_jsonb(ri),to_jsonb(f),to_jsonb(o),to_jsonb(sr))::text
   FROM risk_items ri JOIN risk_families f ON f.id=ri.family_id JOIN risk_observations o ON o.risk_id=ri.id
   JOIN risk_source_records sr USING(source_ref,source_item_key) WHERE ri.id=$1`, b).Scan(&out))
		return out
	}
	original := feedFacts()
	reversed := request
	reversed.ID, reversed.PeerID = b, a
	other := reversed
	other.OperationID += "-reverse"
	type outcome struct {
		receipt *model.RiskReceipt
		err     error
	}
	start := make(chan struct{})
	results := make(chan outcome, 3)
	for _, req := range []model.RiskAssociationRequest{request, reversed, other} {
		go func() {
			<-start
			receipt, err := svc.Associate(ctx, req, actor)
			results <- outcome{receipt, err}
		}()
	}
	close(start)
	var replays int
	for range 3 {
		out := <-results
		require.NoError(t, out.err)
		require.Equal(t, min(a, b), out.receipt.RiskID)
		require.Equal(t, max(a, b), out.receipt.PeerID)
		if out.receipt.Replayed {
			replays++
		}
	}
	require.Equal(t, 1, replays)
	for id, peer := range map[int64]int64{a: b, b: a} {
		page, err := svc.Associations(ctx, id, userM, 1, 1)
		require.NoError(t, err)
		require.EqualValues(t, 1, page.Total)
		require.Len(t, page.Items, 1)
		require.Equal(t, peer, page.Items[0].ID)
		tail, err := svc.Associations(ctx, id, userM, 2, 1)
		require.NoError(t, err)
		require.Empty(t, tail.Items)
		require.EqualValues(t, 1, tail.Total)
	}
	receipt, err := svc.OperationResult(ctx, request.OperationID, actor)
	require.NoError(t, err)
	require.Equal(t, "confirmed", receipt.Status)
	require.Equal(t, b, receipt.PeerID)
	require.Equal(t, before, f.snapshot())
	require.Equal(t, original, feedFacts())
}

func TestRiskAssociationVisibilityConflictsAndNegativePairs(t *testing.T) {
	seedRiskFixture(t)
	svc := newService()
	ctx := t.Context()
	source := seedBasisSource(t)
	a := associationFeedRisk(t, source)
	b := associationFeedRisk(t, seedBasisSource(t))
	c := associationFeedRisk(t, seedBasisSource(t))
	sameSource := associationFeedRisk(t, source)
	admitted, actor := associationAdmission(t)
	write := func(x, y int64, op string) (*model.RiskReceipt, error) {
		return svc.Associate(admitted, model.RiskAssociationRequest{ID: x, PeerID: y, OperationID: op}, actor)
	}
	for _, pair := range [][2]int64{{a, a}, {a, sameSource}} {
		op := uniqueSuffix()
		_, err := write(pair[0], pair[1], op)
		require.ErrorIs(t, err, errcode.ErrInvalidParams)
		_, err = svc.OperationResult(ctx, op, actor)
		require.ErrorIs(t, err, risk.ErrRiskNotFound)
	}
	// Two cycles of the same fingerprint can carry distinct source watermarks.
	sameFamily := associationFeedRisk(t, seedBasisSource(t))
	_, err := testPool.Exec(ctx, `UPDATE risk_items SET family_id=(SELECT family_id FROM risk_items WHERE id=$1),generation=2 WHERE id=$2`, a, sameFamily)
	require.NoError(t, err)
	_, err = write(a, sameFamily, uniqueSuffix())
	require.ErrorIs(t, err, errcode.ErrInvalidParams)

	before, err := svc.History(ctx, a, 1, 100, actor)
	require.NoError(t, err)
	op := uniqueSuffix()
	_, err = write(a, b, op)
	require.NoError(t, err)
	_, err = write(a, c, op)
	require.ErrorIs(t, err, risk.ErrRiskOperationConflict)
	_, err = write(a, c, uniqueSuffix())
	require.NoError(t, err)
	// B moves beyond the actor's only primary scope. Its smaller ID would
	// occupy the first page if filtering happened after pagination.
	_, err = testPool.Exec(ctx, `UPDATE risk_items SET org_id=$2 WHERE id=$1`, b, orgDID)
	require.NoError(t, err)
	page, err := svc.Associations(ctx, a, actor, 1, 1)
	require.NoError(t, err)
	require.EqualValues(t, 1, page.Total)
	require.Len(t, page.Items, 1)
	require.Equal(t, c, page.Items[0].ID)
	_, err = svc.Associations(ctx, b, actor, 1, 1)
	require.ErrorIs(t, err, risk.ErrRiskNotFound)
	after, err := svc.History(ctx, a, 1, 100, actor)
	require.NoError(t, err)
	require.Equal(t, before, after)
	for _, pair := range [][2]int64{{a, b}, {b, a}, {a, c}} {
		receipt, err := write(pair[0], pair[1], op)
		require.Nil(t, receipt)
		require.ErrorIs(t, err, risk.ErrRiskNotFound)
	}
	_, err = write(b, b, uniqueSuffix())
	require.ErrorIs(t, err, risk.ErrRiskNotFound)
	_, err = svc.OperationResult(ctx, op, actor)
	require.ErrorIs(t, err, risk.ErrRiskNotFound)
	_, err = svc.Assess(ctx, model.RiskAssessRequest{ID: a, OperationID: op, ExpectedRevision: "1", Level: "low", Treatment: "mitigate"}, actor)
	require.ErrorIs(t, err, risk.ErrRiskNotFound)
	// A visible but non-manageable anchor must not mask a hidden peer with a 403.
	_, err = testPool.Exec(ctx, `UPDATE user_orgs SET org_member_role='member' WHERE user_id=$1 AND org_id=$2`, actor, orgGID)
	require.NoError(t, err)
	_, err = write(a, b, uniqueSuffix())
	require.ErrorIs(t, err, risk.ErrRiskNotFound)
	_, err = testPool.Exec(ctx, `UPDATE user_orgs SET org_member_role='admin' WHERE user_id=$1 AND org_id=$2`, actor, orgGID)
	require.NoError(t, err)
	// Ownership restores detail access but does not grant primary management.
	_, err = testPool.Exec(ctx, `UPDATE risk_items SET owner_user_id=$2 WHERE id=$1`, b, actor)
	require.NoError(t, err)
	page, err = svc.Associations(ctx, b, actor, 1, 1)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	_, err = write(a, b, op)
	require.ErrorIs(t, err, errcode.ErrNoPermission)
	_, err = svc.OperationResult(ctx, op, actor)
	require.ErrorIs(t, err, risk.ErrRiskNotFound)
}

func TestRiskAssociationHTTPReplayRechecksAdmission(t *testing.T) {
	seedRiskFixture(t)
	ctx := t.Context()
	r, role, actor, pat := associationRouter(t)
	r.POST(associationPath, handler.NewRiskHandler(newService(), nil).Associate)
	req := model.RiskAssociationRequest{ID: associationFeedRisk(t, seedBasisSource(t)), PeerID: associationFeedRisk(t, seedBasisSource(t)), OperationID: uniqueSuffix()}
	body, err := json.Marshal(req)
	require.NoError(t, err)
	send := func() int {
		rec := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, associationPath, bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(rec, request)
		return rec.Code
	}
	require.Equal(t, 200, send())
	for _, p := range []string{assessmentPath, associationPath} {
		_, err = testPool.Exec(ctx, `DELETE FROM casbin_rule WHERE v0=$1 AND v1=$2 AND v2='POST'`, "role::"+role, p)
		require.NoError(t, err)
		require.Equal(t, 403, send())
		_, err = testPool.Exec(ctx, `INSERT INTO casbin_rule(ptype,v0,v1,v2) VALUES('p',$1,$2,'POST')`, "role::"+role, p)
		require.NoError(t, err)
	}
	_, err = testPool.Exec(ctx, `UPDATE personal_access_tokens SET revoked_at=NOW() WHERE id=$1`, pat)
	require.NoError(t, err)
	require.Equal(t, 403, send())
}
