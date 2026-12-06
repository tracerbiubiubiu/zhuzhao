package router

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestReadinessSharedBudget(t *testing.T) {
	for _, failure := range []string{"db", "redis", "storage", "disabled", "healthy"} {
		t.Run(failure, func(t *testing.T) {
			var deadline time.Time
			var calls []string
			check := func(component string) func(context.Context) error {
				return func(ctx context.Context) error {
					calls = append(calls, component)
					d, ok := ctx.Deadline()
					require.True(t, ok)
					if deadline.IsZero() {
						deadline = d
						require.WithinDuration(t, time.Now().Add(2*time.Second), d, 100*time.Millisecond)
					} else {
						require.Equal(t, deadline, d)
					}
					if failure == component {
						return errors.New("sensitive detail")
					}
					return nil
				}
			}
			store := check("storage")
			if failure == "disabled" {
				store = nil
			}
			r := gin.New()
			r.GET("/health/ready", readiness(check("db"), check("redis"), store))
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest("GET", "/health/ready", nil))
			switch failure {
			case "disabled":
				require.Equal(t, []string{"db", "redis"}, calls)
				require.Equal(t, 200, w.Code)
			case "healthy":
				require.Equal(t, []string{"db", "redis", "storage"}, calls)
				require.Equal(t, 200, w.Code)
			default:
				require.Equal(t, 503, w.Code)
				require.JSONEq(t, `{"status":"unhealthy","component":"`+failure+`"}`, w.Body.String())
				require.Equal(t, failure, calls[len(calls)-1])
			}
		})
	}
}
