package middleware

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestCORSAllowList(t *testing.T) {
	for _, tc := range []struct {
		name   string
		allow  []string
		origin string
		method string
		status int
		header string
	}{
		{"listed", []string{"https://ui.example"}, "https://ui.example", "GET", 200, "https://ui.example"},
		{"preflight", []string{"https://ui.example"}, "https://ui.example", "OPTIONS", 204, "https://ui.example"},
		{"unlisted", []string{"https://ui.example"}, "https://ui.example.evil", "GET", 403, ""},
		{"empty", nil, "https://unlisted.example", "GET", 200, ""},
		{"same origin behind proxy", nil, "https://example.org:8443", "POST", 200, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			r.Use(CORS(tc.allow...))
			r.Any("/", func(c *gin.Context) { c.Status(200) })
			req := httptest.NewRequest(tc.method, "https://example.org/", nil)
			req.Header.Set("Origin", tc.origin)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			require.Equal(t, tc.status, w.Code)
			require.Equal(t, tc.header, w.Header().Get("Access-Control-Allow-Origin"))
		})
	}
}
