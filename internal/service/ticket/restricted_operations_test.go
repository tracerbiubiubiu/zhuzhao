package ticket

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/resource"
)

type visibleTicketFixture struct {
	policy string
	ticket model.Ticket
}

func (f visibleTicketFixture) GetVisibleAuthorization(context.Context, int64, resource.Filter) (*model.Ticket, string, error) {
	return &f.ticket, f.policy, nil
}
func (visibleTicketFixture) MatchesLiveOrgPaths(context.Context, int64, []string) (bool, error) {
	return true, nil
}

type writeDelegate struct {
	OrgDelegationChecker
	same, ancestor bool
}

func (d writeDelegate) IsOrgAdminOrOwner(context.Context, int64, int64) (bool, error) {
	return d.same, nil
}
func (d writeDelegate) IsAncestorOwner(context.Context, int64, int64, string) (bool, error) {
	return d.ancestor, nil
}

func TestVisibleTicketWritePolicy(t *testing.T) {
	const reader int64 = 7
	for _, policy := range []string{"participants_only", "role_restricted", "inherit"} {
		for _, source := range []string{"org_admin", "org_owner", "ancestor_owner", "scope_all", "scope_group"} {
			t.Run(policy+"/"+source, func(t *testing.T) {
				scope := &ResolvedScope{AllScope: source == "scope_all"}
				if source == "scope_group" {
					scope.ScopePaths = []string{"root.team"}
				}
				del := writeDelegate{same: source == "org_admin" || source == "org_owner", ancestor: source == "ancestor_owner"}
				res := NewResource(visibleTicketFixture{policy, model.Ticket{OrgPath: "root.team", CreatedBy: 1}}, &fakeResolver{scope}, del)
				for _, action := range []string{"read", "comment", "note", "update", "close", "transition", "assign", "transfer", "delete"} {
					ok, err := res.Authorize(t.Context(), resource.AuthorizeRequest{UserID: reader, Roles: []string{"reader"}, ResourceID: "41", Action: action})
					want := action == "read" || action == "comment" || policy == "inherit" && (del.same || del.ancestor || action == "transfer" || action == "assign")
					require.Equal(t, want, ok, action)
					if want {
						require.NoError(t, err)
					} else {
						require.ErrorIs(t, err, errDenied)
					}
				}
			})
		}
	}
}

func TestRestrictedTicketExplicitWriters(t *testing.T) {
	assignee := int64(2)
	res := NewResource(visibleTicketFixture{"participants_only", model.Ticket{CreatedBy: 1, AssignedTo: &assignee}}, &fakeResolver{&ResolvedScope{}}, writeDelegate{})
	for _, tc := range []struct {
		actor        int64
		role, action string
		allowed      bool
	}{
		{1, "user", "update", true}, {1, "user", "assign", false}, {2, "user", "transfer", true}, {2, "user", "note", true}, {2, "user", "update", false}, {7, "admin", "delete", true}, {7, "superadmin", "assign", true},
	} {
		ok, err := res.Authorize(t.Context(), resource.AuthorizeRequest{UserID: tc.actor, Roles: []string{tc.role}, ResourceID: "41", Action: tc.action})
		require.Equal(t, tc.allowed, ok, tc)
		if tc.allowed {
			require.NoError(t, err)
		} else {
			require.ErrorIs(t, err, errDenied)
		}
	}
}
