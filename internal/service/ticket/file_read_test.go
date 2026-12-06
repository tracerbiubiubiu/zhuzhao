package ticket

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/casbin/casbin/v3"
	casbinmodel "github.com/casbin/casbin/v3/model"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"

	"github.com/tracerbiubiubiu/zhuzhao-utils/jwt"
	"github.com/tracerbiubiubiu/zhuzhao/internal/middleware"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
)

type fileTestIdentity struct{ roles []string }

func (f *fileTestIdentity) GetRoleCodesByUserID(context.Context, int64) ([]string, error) {
	return f.roles, nil
}
func (*fileTestIdentity) FindActiveByHash(_ context.Context, hash string) (int64, string, int64, error) {
	if hash != middleware.HashToken("zpat_fixture") {
		return 0, "", 0, errcode.ErrTokenInvalid
	}
	return 7, "reader", 33, nil
}
func (*fileTestIdentity) TouchLastUsed(context.Context, int64) {}
func TestTicketFileCredentialsRequireDetailGrant(t *testing.T) {
	m, err := casbinmodel.NewModelFromFile("../../../configs/casbin_model.conf")
	require.NoError(t, err)
	enforcer, err := casbin.NewSyncedEnforcer(m)
	require.NoError(t, err)
	_, err = enforcer.AddPolicy("role::reader", "/api/v1/tickets/:id", "GET")
	require.NoError(t, err)
	id := &fileTestIdentity{}
	registry := &riskActionRegistry{allowed: true}
	s := &Service{registry: registry, roleFetcher: id}
	s.SetFileReadEnforcer(enforcer)
	mr := miniredis.RunT(t)
	cache := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = cache.Close() })
	manager := jwt.NewManager(jwt.Config{Secret: "file-test-signature-fixture", AccessTTL: time.Minute})
	token, _, err := manager.GenerateAccessToken(7, "reader", false)
	require.NoError(t, err)
	route := gin.New()
	route.GET("/api/v1/files/*key", middleware.FileAuth(middleware.JWT(manager, cache, id)), func(c *gin.Context) {
		require.EqualValues(t, 7, c.GetInt64("userID"))
		err := s.AuthorizeTicketFileRead(c.Request.Context(), c.GetInt64("userID"), 41)
		switch err {
		case nil:
			c.Status(200)
		case errcode.ErrNoRoles, errcode.ErrNoPermission:
			c.Status(403)
		case errcode.ErrServiceUnavailable:
			c.Status(503)
		case errcode.ErrTicketNotFound:
			c.Status(404)
		default:
			t.Fatalf("unexpected read error %v", err)
		}
	})
	for _, tc := range []struct {
		name            string
		roles           []string
		paused, visible bool
		status          int
	}{
		{"zero", nil, false, true, 403}, {"revoked", []string{"other"}, false, true, 403}, {"projection", []string{"reader"}, true, true, 503}, {"admin projection", []string{"admin"}, true, true, 503}, {"visible", []string{"reader"}, false, true, 200}, {"hidden", []string{"reader"}, false, false, 404}, {"superadmin", []string{"superadmin"}, false, true, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id.roles = tc.roles
			registry.allowed = tc.visible
			middleware.MarkPolicyProjectionAvailable(enforcer)
			if tc.paused {
				middleware.MarkPolicyProjectionUnavailable(enforcer)
			}
			for _, credential := range []string{"jwt", "cookie", "pat"} {
				req := httptest.NewRequest("GET", "/api/v1/files/synthetic", nil)
				switch credential {
				case "cookie":
					req.AddCookie(&http.Cookie{Name: middleware.FileSessionCookieName, Value: token})
				case "pat":
					req.Header.Set("Authorization", "Bearer zpat_fixture")
				default:
					req.Header.Set("Authorization", "Bearer "+token)
				}
				w := httptest.NewRecorder()
				route.ServeHTTP(w, req)
				require.Equal(t, tc.status, w.Code, credential)
			}
		})
	}
}
