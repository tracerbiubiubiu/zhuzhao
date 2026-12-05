package router_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	jwtpkg "github.com/tracerbiubiubiu/zhuzhao-utils/jwt"
	"github.com/tracerbiubiubiu/zhuzhao/internal/handler"
	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/router"
)

type activePAT struct{}

func (activePAT) FindActiveByHash(context.Context, string) (int64, string, int64, error) {
	return 7, "tester", 11, nil
}
func (activePAT) TouchLastUsed(context.Context, int64) {}

func TestPATIssuanceRequiresSession(t *testing.T) {
	manager := jwtpkg.NewManager(jwtpkg.Config{Secret: "synthetic-router-test-key", AccessTTL: time.Minute})
	r := router.New(router.Deps{
		JWTManager: manager, RedisClient: startStubRedis(t), PatLookup: activePAT{},
		AccountSnapshots: activeRouterAccountSnapshots{}, Enforcer: newRouterTestEnforcer(t),
		AuditService: &captureAuditLogger{}, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		RoleFetcher: &stubRoleFetcher{roles: map[int64][]string{7: {"viewer"}}},
	})
	session, _, err := manager.GenerateAccessTokenWithSessionEpoch(7, "tester", false, 0, 3)
	require.NoError(t, err)
	// A session reaches name validation. A PAT must be rejected before input processing.
	for _, tc := range []struct {
		token, body string
		status      int
	}{
		{"zpat_synthetic", `{"name":"fixture","expires_days":0}`, http.StatusForbidden},
		{"zpat_synthetic", "{}", http.StatusForbidden},
		{session, "{}", http.StatusBadRequest},
	} {
		req := httptest.NewRequest("POST", "/api/v1/user/pats", strings.NewReader(tc.body))
		req.Header.Set("Authorization", "Bearer "+tc.token)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, tc.status, w.Code)
	}
}

func TestPromotionHTTPBodyLimits(t *testing.T) {
	// Exercise the production global chain and real JSON handlers. Without an
	// IAM request purpose, successful decoding reaches the service's 403 guard.
	production, _ := newRouterEngine(t, nil)
	r := gin.New()
	r.Use(production.Handlers...)
	h := handler.NewTicketHandler(nil, nil, nil)
	r.POST(model.TicketPromotionPath+"/plan", h.PlanTicketPromotion)
	r.POST(model.TicketPromotionPath+"/apply", h.ApplyTicketPromotion)
	read := func(c *gin.Context) {
		if _, err := io.Copy(io.Discard, c.Request.Body); err != nil {
			c.Status(http.StatusRequestEntityTooLarge)
			return
		}
		c.Status(http.StatusOK)
	}
	r.POST(model.TicketPromotionPath+"/other", read)
	r.GET(model.TicketPromotionPath+"/plan", read)
	for _, action := range []string{"plan", "apply"} {
		for _, size := range []int{1<<20 + 1, (1 << 20) + (1 << 19), model.TicketPromotionMaxBody, model.TicketPromotionMaxBody + 1} {
			req := httptest.NewRequest("POST", model.TicketPromotionPath+"/"+action, strings.NewReader(strings.Repeat(" ", size-2)+"{}"))
			req.Header.Set("Idempotency-Key", "synthetic-operation")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			want := http.StatusForbidden
			if size > model.TicketPromotionMaxBody {
				want = http.StatusBadRequest
			}
			require.Equalf(t, want, w.Code, "%s, %d bytes", action, size)
		}
	}
	for _, route := range []struct{ method, action string }{{"POST", "other"}, {"GET", "plan"}} {
		for _, size := range []int{1 << 20, 1<<20 + 1} {
			req := httptest.NewRequest(route.method, model.TicketPromotionPath+"/"+route.action, strings.NewReader(strings.Repeat(" ", size)))
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			want := http.StatusOK
			if size > 1<<20 {
				want = http.StatusRequestEntityTooLarge
			}
			require.Equal(t, want, w.Code)
		}
	}
}
