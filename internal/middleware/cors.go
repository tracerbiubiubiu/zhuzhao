package middleware

import (
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

// CORS 跨域中间件。
// With no allowed origins, omit CORS headers. Same-origin clients behind a
// reverse proxy may carry a public Origin different from the upstream Host.
func CORS(origins ...string) gin.HandlerFunc {
	config := cors.DefaultConfig()
	if len(origins) == 0 {
		return func(c *gin.Context) { c.Next() }
	}
	config.AllowOrigins = origins
	config.AllowHeaders = append(config.AllowHeaders, "Authorization", "X-Request-Id", "Idempotency-Key", "X-Operation-ID")
	config.ExposeHeaders = append(config.ExposeHeaders, "X-Ticket-Definition-Reason", "X-Operation-ID")
	return cors.New(config)
}
