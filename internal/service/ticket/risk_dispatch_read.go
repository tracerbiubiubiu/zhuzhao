package ticket

import (
	"context"
	"strconv"

	"github.com/tracerbiubiubiu/zhuzhao/internal/middleware"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
)

func (s *Service) CanReadRiskDispatchTicket(ctx context.Context, actorID, ticketID int64) bool {
	purpose, ok := middleware.IAMRequestFromContext(ctx)
	if !ok || purpose.UserID != actorID {
		return false
	}
	if err := s.freshCommandCredential(ctx, actorID, purpose); err != nil {
		return false
	}
	path := "/api/v1/tickets/" + strconv.FormatInt(ticketID, 10)
	roles, err := s.freshCommandRoles(ctx, actorID, purpose.Model, ticketPolicyRoute{path: path, method: "GET"})
	if err != nil {
		return false
	}
	ctx = context.WithValue(ctx, ticketCommandRolesKey{}, ticketCommandRoles{actor: actorID, roles: roles})
	_, err = s.Get(ctx, ticketID, actorID)
	return err == nil
}

// RiskDispatchReportRead identifies the detail route required for a report read.
type RiskDispatchReportRead uint8

const (
	RiskDispatchReportSummary RiskDispatchReportRead = iota
	RiskDispatchReportTickets
	RiskDispatchReportRisks
)

// RiskDispatchVisibleTicketsWhere resolves the live ticket scope after checking
// report and list access plus the corresponding detail grant for a page.
func (s *Service) RiskDispatchVisibleTicketsWhere(ctx context.Context, actorID int64, read RiskDispatchReportRead) (string, []any, bool, error) {
	purpose, ok := middleware.IAMRequestFromContext(ctx)
	if !ok || purpose.UserID != actorID || purpose.Path != riskDispatchStatsPath || purpose.Method != "GET" || purpose.SelfService {
		return "", nil, false, errcode.ErrNoPermission
	}
	if err := s.freshCommandCredential(ctx, actorID, purpose); err != nil {
		return "", nil, false, err
	}
	roles, policies, err := s.freshCommandAuthorization(ctx, actorID)
	if err != nil {
		return "", nil, false, err
	}
	if err := checkRiskDispatchReportGrants(purpose.Model, roles, policies, read); err != nil {
		return "", nil, false, err
	}
	ctx = context.WithValue(ctx, ticketCommandRolesKey{}, ticketCommandRoles{actor: actorID, roles: roles})
	scope, err := s.resolveListFilter(ctx, actorID)
	return scope.Where, scope.Args, scope.Unscoped, err
}

const riskDispatchStatsPath = "/api/v1/risk-items/dispatch-statistics"

// Check the registered route-wide grants. A detail policy cannot stand in
// for the report grant, and an individual object policy cannot cover a page.
func checkRiskDispatchReportGrants(model string, roles []string, policies [][]string, read RiskDispatchReportRead) error {
	var detailPolicy, detailPath string
	switch read {
	case RiskDispatchReportSummary:
	case RiskDispatchReportTickets:
		detailPolicy, detailPath = "/api/v1/tickets/:id", "/api/v1/tickets/0"
	case RiskDispatchReportRisks:
		detailPolicy, detailPath = "/api/v1/risk-items/:id", "/api/v1/risk-items/0"
	default:
		return errcode.ErrNoPermission
	}

	var summary, detail [][]string
	for _, policy := range policies {
		switch policy[1] {
		case "*", riskDispatchStatsPath, "/api/v1/tickets":
			summary = append(summary, policy)
		}
		if detailPolicy != "" && (policy[1] == detailPolicy || policy[1] == "*") {
			detail = append(detail, policy)
		}
	}

	grants, err := commandRouteGrants(model, roles, summary,
		[]ticketPolicyRoute{{riskDispatchStatsPath, "GET"}, {"/api/v1/tickets", "GET"}})
	if err != nil {
		return err
	}
	if !grants[0] || !grants[1] {
		return errcode.ErrNoPermission
	}
	if detailPolicy == "" {
		return nil
	}

	// Match the registered route-wide policy against a numeric path, as
	// required by the Casbin ticket detail matcher.
	grants, err = commandRouteGrants(model, roles, detail, []ticketPolicyRoute{{detailPath, "GET"}})
	if err != nil {
		return err
	}
	if !grants[0] {
		return errcode.ErrNoPermission
	}
	return nil
}
