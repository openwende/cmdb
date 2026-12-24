package server

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/openwende/cmdb/server/pkg/config"
)

const (
	defaultCORSAllowMethods = "GET, POST, PUT, DELETE, OPTIONS"
	// Per the Fetch specification, "*" in Access-Control-Allow-Headers does not
	// cover Authorization, so we expand wildcard/empty configs to explicit headers.
	defaultCORSAllowHeaders = "Authorization, Content-Type, Content-Length, Accept, Accept-Encoding, Origin, Cache-Control, X-Requested-With, X-CSRF-Token"
)

func newCORSMiddleware(cfg config.CORSConfig) gin.HandlerFunc {
	if !cfg.Enabled {
		return func(c *gin.Context) {
			c.Next()
		}
	}

	allowAllOrigins := false
	allowedOrigins := make(map[string]struct{}, len(cfg.AllowOrigins))
	for _, origin := range cfg.AllowOrigins {
		trimmed := strings.TrimSpace(origin)
		if trimmed == "" {
			continue
		}
		if trimmed == "*" {
			allowAllOrigins = true
			continue
		}
		allowedOrigins[trimmed] = struct{}{}
	}

	allowMethods := joinNonEmpty(cfg.AllowMethods, ", ")
	if allowMethods == "" {
		allowMethods = defaultCORSAllowMethods
	}

	allowHeaders := resolveAllowHeaders(cfg.AllowHeaders)
	exposeHeaders := joinNonEmpty(cfg.ExposeHeaders, ", ")

	maxAge := ""
	if cfg.MaxAge > 0 {
		maxAge = strconv.Itoa(cfg.MaxAge)
	}

	return func(c *gin.Context) {
		origin := strings.TrimSpace(c.GetHeader("Origin"))
		if origin == "" {
			c.Next()
			return
		}

		_, explicitMatch := allowedOrigins[origin]
		switch {
		case explicitMatch:
			c.Writer.Header().Set("Access-Control-Allow-Origin", origin)
			c.Writer.Header().Add("Vary", "Origin")
			if cfg.AllowCredentials {
				c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
			}
		case allowAllOrigins:
			// Never combine wildcard Access-Control-Allow-Origin with credentials.
			c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		default:
			c.Writer.Header().Add("Vary", "Origin")
			if c.Request.Method == http.MethodOptions {
				c.AbortWithStatus(http.StatusForbidden)
				return
			}
			c.Next()
			return
		}

		if exposeHeaders != "" {
			c.Writer.Header().Set("Access-Control-Expose-Headers", exposeHeaders)
		}

		if c.Request.Method == http.MethodOptions {
			c.Writer.Header().Set("Access-Control-Allow-Methods", allowMethods)
			c.Writer.Header().Set("Access-Control-Allow-Headers", allowHeaders)
			if maxAge != "" {
				c.Writer.Header().Set("Access-Control-Max-Age", maxAge)
			}
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}

func resolveAllowHeaders(headers []string) string {
	filtered := make([]string, 0, len(headers))
	for _, h := range headers {
		trimmed := strings.TrimSpace(h)
		if trimmed == "" {
			continue
		}
		if trimmed == "*" {
			return defaultCORSAllowHeaders
		}
		filtered = append(filtered, trimmed)
	}
	if len(filtered) == 0 {
		return defaultCORSAllowHeaders
	}
	return strings.Join(filtered, ", ")
}

func joinNonEmpty(items []string, sep string) string {
	filtered := make([]string, 0, len(items))
	for _, item := range items {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			filtered = append(filtered, trimmed)
		}
	}
	return strings.Join(filtered, sep)
}
