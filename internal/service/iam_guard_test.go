package service

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/tracerbiubiubiu/zhuzhao/internal/middleware"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
)

func TestC05IAMCredentialAccountPolicy(t *testing.T) {
	current, prior, legacy := int64(7), int64(6), int64(0)
	for _, tt := range []struct {
		name    string
		purpose middleware.IAMRequestPurpose
		status  int
		deleted bool
		want    bool
	}{
		{name: "current session", purpose: middleware.IAMRequestPurpose{SessionEpoch: &current}, status: 1, want: true},
		{name: "prior session epoch", purpose: middleware.IAMRequestPurpose{SessionEpoch: &prior}, status: 1},
		{name: "legacy session", purpose: middleware.IAMRequestPurpose{SessionEpoch: &legacy}, status: 1},
		{name: "independent PAT", purpose: middleware.IAMRequestPurpose{PATID: 42}, status: 1, want: true},
		{name: "missing facts", status: 1},
		{name: "ambiguous facts", purpose: middleware.IAMRequestPurpose{SessionEpoch: &current, PATID: 42}, status: 1},
		{name: "inactive account", purpose: middleware.IAMRequestPurpose{SessionEpoch: &current}},
		{name: "deleted account", purpose: middleware.IAMRequestPurpose{PATID: 42}, status: 1, deleted: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			account := repository.AccountSecuritySnapshot{Status: tt.status, Deleted: tt.deleted, SessionEpoch: current, ProjectionEpoch: prior}
			require.Equal(t, tt.want, currentC05AccountCredential(tt.purpose, account))
		})
	}
}

type iamBindTestRoles struct{}

func (iamBindTestRoles) GetRoleCodesByUserID(context.Context, int64) ([]string, error) {
	return []string{"admin"}, nil
}

func TestOrgRoleBindRechecksCurrentCredential(t *testing.T) {
	s, _, _ := newC05WireAuth(t)
	path := "/api/v1/orgs/roles/bind"
	for _, cred := range []string{"stale session", "revoked PAT"} {
		t.Run(cred, func(t *testing.T) {
			router := gin.New()
			router.POST(path, func(c *gin.Context) {
				c.Set("userID", int64(42))
				if cred == "stale session" {
					c.Set("session_epoch", int64(6))
				} else {
					c.Set("pat_id", int64(8))
				}
			}, middleware.SelfService(), middleware.CasbinAuth(nil, iamBindTestRoles{}, nil), func(c *gin.Context) {
				err := authorizeIAMCommand(c.Request.Context(), "org.role.bind", 42, s.userRepo)
				require.ErrorIs(t, err, errcode.ErrNoPermission)
				c.Status(403)
			})
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest("POST", path, nil))
			require.Equal(t, 403, w.Code)
		})
	}
}
