package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tracerbiubiubiu/zhuzhao/internal/model"
	"github.com/tracerbiubiubiu/zhuzhao/internal/pkg/errcode"
	ticketsvc "github.com/tracerbiubiubiu/zhuzhao/internal/service/ticket"
)

func TestTicketConfigurationTypesQuery(t *testing.T) {
	router := gin.New()
	h := NewTicketHandler(&ticketsvc.Service{}, nil, nil)
	const path = "/api/v1/ticket-types"
	router.GET(path, h.ListTicketConfigurationTypes)
	// Valid requests reach the service, which refuses a missing IAM purpose.
	for _, tc := range []struct {
		name, query  string
		status, code int
	}{
		{"omitted", "", http.StatusForbidden, errcode.ErrNoPermission.Code},
		{"false", "?include_inactive=false", http.StatusForbidden, errcode.ErrNoPermission.Code},
		{"true", "?include_inactive=true", http.StatusForbidden, errcode.ErrNoPermission.Code},
		{"invalid", "?include_inactive=abc", http.StatusBadRequest, errcode.ErrInvalidParams.Code},
		{"empty", "?include_inactive=", http.StatusBadRequest, errcode.ErrInvalidParams.Code},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path+tc.query, nil))
			require.Equal(t, tc.status, w.Code)
			var body struct {
				Code int `json:"code"`
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			require.Equal(t, tc.code, body.Code)
		})
	}
}

func TestTicketConfigurationTypesListOption(t *testing.T) {
	for _, tc := range []struct {
		name, query string
		want        bool
	}{{"default", "", false}, {"explicit_false", "?include_inactive=false", false}, {"explicit_true", "?include_inactive=true", true}} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/ticket-types"+tc.query, nil)
			c.Set("userID", int64(42))
			called := false
			serveTicketConfigurationTypes(c, func(ctx context.Context, actor int64, includeInactive bool) ([]*model.TicketType, error) {
				called = true
				require.EqualValues(t, 42, actor)
				require.Equal(t, tc.want, includeInactive)
				return []*model.TicketType{}, nil
			})
			require.True(t, called)
			require.Equal(t, http.StatusOK, w.Code)
			var body struct{ Data map[string][]model.TicketType }
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			require.Equal(t, []model.TicketType{}, body.Data["types"])
		})
	}
}
