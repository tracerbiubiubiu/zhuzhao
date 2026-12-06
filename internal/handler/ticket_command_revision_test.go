package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOrdinaryCommandsRejectInvalidRevisionAtBinding(t *testing.T) {
	r := gin.New()
	h := &TicketHandler{}
	r.POST("/update", h.Update)
	r.POST("/assign", h.Assign)
	r.POST("/close", h.Close)
	for _, path := range []string{"/update", "/assign", "/close"} {
		for _, raw := range []string{`"0"`, "0", `"-1"`, "2.5", `" 5"`, `""`} {
			req := httptest.NewRequest("POST", path, strings.NewReader(`{"id":"1","expected_revision":`+raw+`}`))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			require.Equal(t, http.StatusBadRequest, w.Code, "%s %s", path, raw)
		}
	}
}
