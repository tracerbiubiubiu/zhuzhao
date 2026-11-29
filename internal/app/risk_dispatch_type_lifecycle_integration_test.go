//go:build integration

package app

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/resource"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
	"github.com/tracerbiubiubiu/zhuzhao/internal/service"
	"github.com/tracerbiubiubiu/zhuzhao/internal/service/risk"
	"github.com/tracerbiubiubiu/zhuzhao/internal/service/riskdispatch"
	"github.com/tracerbiubiubiu/zhuzhao/internal/service/ticket"
	"github.com/tracerbiubiubiu/zhuzhao/internal/testutil"
)

func TestPhase6RiskDispatchTypeLifecycle(t *testing.T) {
	db, cleanup, err := testutil.SetupPostgresShared()
	require.NoError(t, err)
	t.Cleanup(cleanup)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)

	const code = "p617_risk_dispatch"
	var owner, org int64
	require.NoError(t, db.QueryRow(ctx, `
		INSERT INTO users(username,password,status) VALUES($1,'synthetic-only',1) RETURNING id`, code).Scan(&owner))
	require.NoError(t, db.QueryRow(ctx, `
		INSERT INTO organizations(code,name,path) VALUES($1::text,$1::text,$1::text::ltree) RETURNING id`, code).Scan(&org))
	_, err = db.Exec(ctx, `INSERT INTO user_orgs(user_id,org_id,is_primary,org_member_role) VALUES($1,$2,true,'owner')`, owner, org)
	require.NoError(t, err)

	_, err = db.Exec(ctx, `
		WITH role AS (INSERT INTO roles(code,name,priority) VALUES($1::text,$1::text,60) RETURNING id)
		INSERT INTO user_roles(user_id,role_id) SELECT $2,id FROM role`, code, owner)
	require.NoError(t, err)
	roles := service.NewRBACService(repository.NewRoleRepo(db), repository.NewUserRepo(db), repository.NewMenuRepo(db), nil)

	repo := repository.NewTicketRepo(db)
	tickets := ticket.NewTicketService(db, repo, repository.NewOrgRepo(db), resource.NewRegistry(),
		roles, service.NewOrgDelegationService(db), nil, nil, nil)
	_, err = tickets.CreateTicketType(ctx, &model.CreateTicketTypeRequest{
		Code: code, Name: "Synthetic remediation",
		States:      json.RawMessage(`["open","assigned","in_progress","pending_verify","closed","rejected"]`),
		Transitions: json.RawMessage(`{"open":["assigned"],"assigned":["in_progress"],"in_progress":["pending_verify"],"pending_verify":["pending_verify","closed","rejected","in_progress"],"closed":[],"rejected":[]}`),
	})
	require.NoError(t, err)
	draft, err := repo.GetTicketType(ctx, code)
	require.NoError(t, err)
	published, changed, err := tickets.PublishTicketType(ctx, draft, owner)
	require.NoError(t, err)
	require.True(t, changed)

	ports := riskDispatchTicketPorts{service: tickets, repo: repo, pool: db, remediation: true}
	risks := risk.NewServiceWithTicketViews(db, nil, ports)
	dispatch := riskdispatch.NewDispatcher(riskdispatch.DispatcherDeps{
		DB: db, Tx: risks, Authorizer: risks, Facts: risks, Commit: risks,
		Tickets: ports, TicketViews: ports, Owners: riskDispatchOwnerDirectory{}, Definitions: ports,
	})
	_, err = db.Exec(ctx, `
		INSERT INTO risk_dispatch_targets(management_org_id,target_org_id,type_code,approved_scope,enabled)
		VALUES($1,$1,$2,'synthetic-scope',true)`, org, code)
	require.NoError(t, err)

	plan := func(suffix string) (int64, riskdispatch.ApplyInput) {
		t.Helper()
		item, err := risks.Create(ctx, model.RiskCreateRequest{
			OperationID: "p617-create-" + suffix, Title: "Synthetic observation", OrgID: org, OwnerUserID: &owner,
			FindingKey: "finding-" + suffix, AssetRef: &model.RiskAssetRef{Provider: "synthetic", ExternalID: "asset-" + suffix},
		}, owner)
		require.NoError(t, err)
		deadline := time.Now().Add(48 * time.Hour)
		assessed, err := risks.Assess(ctx, model.RiskAssessRequest{
			OperationID: "p617-assess-" + suffix, ID: item.Risk.ID, ExpectedRevision: strconv.FormatInt(item.Risk.Revision, 10),
			Level: "high", Treatment: "mitigate", Deadline: &deadline, AssessmentNote: "Synthetic assessment",
		}, owner)
		require.NoError(t, err)
		preview, err := dispatch.Plan(ctx, owner, riskdispatch.PlanInput{
			Items: []riskdispatch.RiskExpected{{ID: item.Risk.ID, Revision: assessed.Risk.Revision}}, TargetOrgID: org, TargetTypeCode: code,
		})
		require.NoError(t, err)
		require.Empty(t, preview.Blocked)
		require.Len(t, preview.Groups, 1)
		return item.Risk.ID, riskdispatch.ApplyInput{OperationID: "p617-dispatch-" + suffix, PlanID: uuid.MustParse(preview.PlanID), PlanHash: preview.PlanHash}
	}

	firstID, first := plan("active")
	deniedID, denied := plan("before-stop")
	applied, err := dispatch.Apply(ctx, owner, first)
	require.NoError(t, err)
	require.Equal(t, "completed", applied.Status)
	require.Len(t, applied.Groups, 1)
	require.Equal(t, owner, applied.Groups[0].OwnerUserID)
	var pinned, assignee int64
	var ticketStatus, riskStatus string
	require.NoError(t, db.QueryRow(ctx, `
		SELECT t.definition_version,t.assigned_to,t.status,r.status
		FROM risk_ticket_links l JOIN risk_dispatch_groups g ON g.id=l.group_id
		JOIN tickets t ON t.id=g.ticket_id JOIN risk_items r ON r.id=l.risk_id
		WHERE l.risk_id=$1 AND t.type_code=$2`, firstID, code).Scan(&pinned, &assignee, &ticketStatus, &riskStatus))
	require.Equal(t, published.DefinitionVersion, pinned)
	require.Equal(t, owner, assignee)
	require.Equal(t, ticket.StatusAssigned, ticketStatus)
	require.Equal(t, "remediating", riskStatus)

	t.Run("dispatched ticket freezes publication", func(t *testing.T) {
		draft, err := tickets.UpdateTicketType(ctx, code, &model.UpdateTicketTypeRequest{TransitionMeta: json.RawMessage(`{"open":{"sla_due_hours":3}}`)})
		require.NoError(t, err)
		_, _, err = tickets.PublishTicketType(ctx, draft, owner)
		var rejection *errcode.Error
		require.ErrorAs(t, err, &rejection)
		require.Equal(t, errcode.ErrConflict.Code, rejection.Code)
		current, err := repo.GetTicketType(ctx, code)
		require.NoError(t, err)
		require.Equal(t, published.DefinitionVersion, *current.CurrentPublishedVersion)
	})

	inactive := false
	_, err = tickets.UpdateTicketType(ctx, code, &model.UpdateTicketTypeRequest{IsActive: &inactive})
	require.NoError(t, err)
	outcome, err := dispatch.Apply(ctx, owner, denied)
	require.NoError(t, err)
	require.Equal(t, "failed", outcome.Status)
	require.Len(t, outcome.Groups, 1)
	require.Len(t, outcome.Groups[0].Items, 1)
	require.Equal(t, riskdispatch.ItemConflict, outcome.Groups[0].Items[0].Result)
	require.Equal(t, riskdispatch.ReasonTargetDefinitionChanged, outcome.Groups[0].Items[0].Reason)
	var ticketCount, deniedLinks int
	require.NoError(t, db.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM tickets WHERE type_code=$1),
		       (SELECT count(*) FROM risk_ticket_links WHERE risk_id=$2),
		       (SELECT status FROM risk_items WHERE id=$2)`, code, deniedID).Scan(&ticketCount, &deniedLinks, &riskStatus))
	require.Equal(t, 1, ticketCount)
	require.Zero(t, deniedLinks)
	require.Equal(t, "assessed", riskStatus)
}
