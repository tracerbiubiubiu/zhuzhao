package ticket

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/tracerbiubiubiu/zhuzhao/internal/middleware"
	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
	"github.com/tracerbiubiubiu/zhuzhao/internal/repository"
)

type configTestRoles struct{}

func (configTestRoles) GetRoleCodesByUserID(context.Context, int64) ([]string, error) {
	return []string{"operator"}, nil
}

func TestAdminWritesRejectSelfServicePurpose(t *testing.T) {
	pool, err := pgxpool.New(t.Context(), "postgres://localhost/test")
	require.NoError(t, err)
	pool.Close()
	svc := &Service{db: pool, ticketRepo: repository.NewTicketRepo(pool)}
	dispatch := NewDispatchService(repository.NewAssignmentRuleRepo(pool), svc, nil)
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("userID", int64(7))
		c.Set("session_epoch", int64(1))
		c.Next()
	}, middleware.SelfService(), middleware.CasbinAuth(nil, configTestRoles{}, nil))
	router.POST("/self", func(c *gin.Context) {
		_, err := svc.CreateTicketType(c.Request.Context(), &model.CreateTicketTypeRequest{Code: "test", Name: "test"})
		require.ErrorIs(t, err, errcode.ErrNoPermission)
		_, err = dispatch.CreateRule(c.Request.Context(), &model.CreateAssignmentRuleRequest{}, 7)
		require.ErrorIs(t, err, errcode.ErrNoPermission)
		c.Status(204)
	})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("POST", "/self", nil))
	require.Equal(t, 204, w.Code)
}

func TestRejectedTicketAssignmentCapabilities(t *testing.T) {
	actor := int64(7)
	row := &model.Ticket{Status: StatusRejected, AssignedTo: &actor}
	for _, clear := range []bool{false, true} {
		require.Equal(t, new(bool), (&Service{}).assignmentEntry(t.Context(), row, nil, actor, clear))
	}
}
