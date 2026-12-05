package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMaskSensitive_NestedArrays(t *testing.T) {
	for name, input := range map[string]string{
		"direct map": `{"child":{"PaSsWoRd":"synthetic-secret"}}`,
		"webhook":    `{"config":{"Webhook_URL":"synthetic-secret"}}`,
		"array":      `{"rows":[{"secret":"synthetic-secret"}]}`,
		"two arrays": `{"rows":[[{"Refresh_Token":"synthetic-secret"}]]}`,
		"three arrays": `{"rows":[[[{"old_password":"synthetic-secret",` +
			`"items":[[{"new_password":"synthetic-secret","TOKEN":"synthetic-secret"}]]}]]]}`,
	} {
		t.Run(name, func(t *testing.T) {
			out := maskSensitive([]byte(input))
			require.True(t, json.Valid([]byte(out)), "audit body remains JSON")
			assert.NotContains(t, out, "synthetic-secret")
			assert.Contains(t, out, `"***"`)
		})
	}

	const safe = `{"rows":[[null,42,true,"text",{"tokens":"keep","description":"keep"}],[]]}`
	assert.JSONEq(t, safe, maskSensitive([]byte(safe)), "non-sensitive JSON keeps its shape and values")
}

type nestedRedactionAuditCapture struct{ entry AuditLogEntry }

func (a *nestedRedactionAuditCapture) Insert(_ context.Context, entry AuditLogEntry) error {
	a.entry = entry
	return nil
}

func TestAuditLog_NestedArrayRedaction(t *testing.T) {
	gin.SetMode(gin.TestMode)
	sink := &nestedRedactionAuditCapture{}
	router := gin.New()
	router.Use(AuditLog(sink))
	router.POST("/probe", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"rows": []any{[]any{gin.H{
			"refresh_token": "synthetic-response-token", "safe": "kept",
		}}}}})
	})
	body := `{"params":{"rows":[[{"PaSsWoRd":"synthetic-request-password","safe":"kept"}]]},"password":"direct"}`
	request := httptest.NewRequest(http.MethodPost, "/probe", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	require.Equal(t, http.StatusOK, response.Code)
	assert.Contains(t, sink.entry.RequestBody, `"password":"***"`, "direct-mask positive control")
	assert.NotContains(t, sink.entry.RequestBody, "synthetic-request-password")
	assert.NotContains(t, sink.entry.ResponseSummary, "synthetic-response-token")
	assert.Contains(t, sink.entry.RequestBody, "kept")
	assert.Contains(t, sink.entry.ResponseSummary, "kept")
	assert.Contains(t, response.Body.String(), "synthetic-response-token", "response capture does not mutate the response")
}

func TestTicketDiscussionAndNotificationAuditMetadata(t *testing.T) {
	for _, route := range []struct{ method, pattern, path string }{
		{"POST", "/api/v1/tickets/notes", "/api/v1/tickets/notes"},
		{"POST", "/api/v1/tickets/comments", "/api/v1/tickets/comments"},
		{"GET", "/api/v1/tickets/:id/comments", "/api/v1/tickets/17/comments"},
		{"GET", "/api/v1/notifications", "/api/v1/notifications"},
		{"POST", "/api/v1/notifications", "/api/v1/notifications"},
		{"POST", "/api/v1/notifications/update", "/api/v1/notifications/update"},
		{"POST", "/api/v1/notifications/delete", "/api/v1/notifications/delete"},
	} {
		t.Run(route.method+route.path, func(t *testing.T) {
			for _, status := range []int{http.StatusOK, http.StatusForbidden} {
				sink := &nestedRedactionAuditCapture{}
				router := gin.New()
				router.Use(AuditLog(sink))
				router.Handle(route.method, route.pattern, func(c *gin.Context) {
					c.Set("userID", int64(7))
					c.JSON(status, gin.H{"content": "synthetic-note", "webhook_url": "synthetic-url"})
				})
				w := httptest.NewRecorder()
				req := httptest.NewRequest(route.method, route.path, strings.NewReader(`{"content":"synthetic-note","webhook_url":"synthetic-url"}`))
				router.ServeHTTP(w, req)
				require.Contains(t, w.Body.String(), "synthetic-note")
				require.EqualValues(t, 7, sink.entry.UserID)
				require.Equal(t, route.path, sink.entry.Path)
				require.Equal(t, status, sink.entry.StatusCode)
				require.Empty(t, sink.entry.RequestBody)
				require.Empty(t, sink.entry.ResponseSummary)
			}
		})
	}
}

func TestNotificationAuditRecordsConfirmedChannelID(t *testing.T) {
	for _, path := range []string{"/api/v1/notifications", "/api/v1/notifications/update", "/api/v1/notifications/delete"} {
		t.Run(path, func(t *testing.T) {
			sink := &nestedRedactionAuditCapture{}
			engine := gin.New()
			engine.Use(AuditLog(sink))
			engine.POST(path, func(c *gin.Context) {
				RecordNotificationConfigID(c, 57)
				c.JSON(http.StatusOK, gin.H{"webhook_url": "response-marker"})
			})
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, path,
				strings.NewReader(`{"channel_id":99,"webhook_url":"request-marker"}`))
			engine.ServeHTTP(w, req)
			require.Equal(t, http.StatusOK, w.Code)
			require.JSONEq(t, `{"channel_id":"57"}`, sink.entry.RequestBody)
			require.Empty(t, sink.entry.ResponseSummary)
		})
	}
}
