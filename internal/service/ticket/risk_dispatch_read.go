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

// RiskDispatchVisibleTicketsWhere resolves the live ticket read scope for the
// report. Its list and detail links use the same route grants as normal reads.
func (s *Service) RiskDispatchVisibleTicketsWhere(ctx context.Context, actorID int64) (string, []any, bool, error) {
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
	if err := checkRiskDispatchReportGrants(purpose.Model, roles, policies); err != nil {
		return "", nil, false, err
	}
	ctx = context.WithValue(ctx, ticketCommandRolesKey{}, ticketCommandRoles{actor: actorID, roles: roles})
	scope, err := s.resolveListFilter(ctx, actorID)
	return scope.Where, scope.Args, scope.Unscoped, err
}

const riskDispatchStatsPath = "/api/v1/risk-items/dispatch-statistics"

// Check the registered route-wide grants. A detail policy cannot stand in
// for the report grant, and an individual object policy cannot cover a page.
func checkRiskDispatchReportGrants(model string, roles []string, policies [][]string) error {
	var summary, detail [][]string
	for _, policy := range policies {
		switch policy[1] {
		case "*":
			summary = append(summary, policy)
			detail = append(detail, policy)
		case riskDispatchStatsPath, "/api/v1/tickets":
			summary = append(summary, policy)
		case "/api/v1/tickets/:id", "/api/v1/risk-items/:id":
			detail = append(detail, policy)
		}
	}
	checks := []struct {
		policies [][]string
		routes   []ticketPolicyRoute
	}{
		{summary, []ticketPolicyRoute{{riskDispatchStatsPath, "GET"}, {"/api/v1/tickets", "GET"}}},
		// The Casbin ticket detail matcher requires a numeric path. These
		// probes use only the registered route templates and global policies.
		{detail, []ticketPolicyRoute{{"/api/v1/tickets/0", "GET"}, {"/api/v1/risk-items/0", "GET"}}},
	}
	for _, check := range checks {
		grants, err := commandRouteGrants(model, roles, check.policies, check.routes)
		if err != nil {
			return err
		}
		for _, allowed := range grants {
			if !allowed {
				return errcode.ErrNoPermission
			}
		}
	}
	return nil
}
