package auth

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/openwende/cmdb/server/internal/types"
)

const currentUserContextKey = "auth.currentUser"

type CurrentUser struct {
	UserID   uuid.UUID
	Username string
	Roles    []string
}

type Middleware struct {
	manager  *JWTManager
	resolver ScopeResolver
}

func NewMiddleware(manager *JWTManager) *Middleware {
	return &Middleware{manager: manager}
}

func NewMiddlewareWithScope(manager *JWTManager, resolver ScopeResolver) *Middleware {
	return &Middleware{
		manager:  manager,
		resolver: resolver,
	}
}

func (m *Middleware) Manager() *JWTManager {
	return m.manager
}

func (m *Middleware) ScopeResolver() ScopeResolver {
	return m.resolver
}

func GetCurrentUser(c *gin.Context) (*CurrentUser, bool) {
	value, ok := c.Get(currentUserContextKey)
	if !ok {
		return nil, false
	}
	user, ok := value.(*CurrentUser)
	return user, ok
}

// attachUser 记录已认证用户并解析其业务访问范围：gin 上下文供 handler 读取，
// 请求 context 同时携带操作人与 AccessScope，供 REST service/storage 过滤复用。
func (m *Middleware) attachUser(c *gin.Context, user *CurrentUser) error {
	c.Set(currentUserContextKey, user)
	operator := user.Username
	if operator == "" {
		operator = user.UserID.String()
	}
	ctx := WithOperator(c.Request.Context(), operator)

	var scope AccessScope
	if m.resolver != nil {
		var err error
		scope, err = m.resolver.Resolve(ctx, user)
		if err != nil {
			return err
		}
	} else {
		scope = NewAccessScope(user, nil)
	}
	c.Request = c.Request.WithContext(WithAccessScope(ctx, scope))
	return nil
}

func (m *Middleware) OptionalAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		user, err := m.authenticate(c)
		if err == nil && user != nil {
			if resolveErr := m.attachUser(c, user); resolveErr != nil {
				c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve access scope"})
				return
			}
		}
		c.Next()
	}
}

func (m *Middleware) RequireAuthenticated() gin.HandlerFunc {
	return func(c *gin.Context) {
		user, err := m.authenticate(c)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		if err := m.attachUser(c, user); err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve access scope"})
			return
		}
		c.Next()
	}
}

func (m *Middleware) RequireWriter() gin.HandlerFunc {
	return func(c *gin.Context) {
		user, ok := GetCurrentUser(c)
		if !ok {
			var err error
			user, err = m.authenticate(c)
			if err != nil {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
				return
			}
		}

		if !hasRole(user.Roles, types.AuthRoleAdmin, types.AuthRoleEditor) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return
		}
		if !ok {
			if err := m.attachUser(c, user); err != nil {
				c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve access scope"})
				return
			}
		}
		c.Next()
	}
}

func (m *Middleware) RequireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		user, ok := GetCurrentUser(c)
		if !ok {
			var err error
			user, err = m.authenticate(c)
			if err != nil {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
				return
			}
		}

		if !hasRole(user.Roles, types.AuthRoleAdmin) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return
		}
		if !ok {
			if err := m.attachUser(c, user); err != nil {
				c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve access scope"})
				return
			}
		}
		c.Next()
	}
}

func (m *Middleware) ProtectAPI() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodOptions {
			c.Next()
			return
		}

		path := c.Request.URL.Path
		if path == "/health" || !strings.HasPrefix(path, "/api/") {
			c.Next()
			return
		}
		if path == "/api/v1/auth/login" {
			c.Next()
			return
		}

		user, err := m.authenticate(c)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}

		if path != "/api/v1/auth/me" {
			switch c.Request.Method {
			case http.MethodGet, http.MethodHead:
			default:
				if !hasRole(user.Roles, types.AuthRoleAdmin, types.AuthRoleEditor) {
					c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "forbidden"})
					return
				}
			}
		}

		if err := m.attachUser(c, user); err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve access scope"})
			return
		}
		c.Next()
	}
}

func (m *Middleware) authenticate(c *gin.Context) (*CurrentUser, error) {
	authHeader := strings.TrimSpace(c.GetHeader("Authorization"))
	if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
		return nil, http.ErrNoCookie
	}

	tokenString := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	claims, err := m.manager.ParseToken(tokenString)
	if err != nil {
		return nil, err
	}

	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return nil, err
	}

	return &CurrentUser{
		UserID:   userID,
		Username: claims.PreferredUsername,
		Roles:    claims.Roles,
	}, nil
}

func hasRole(roles []string, expected ...string) bool {
	roleSet := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		roleSet[role] = struct{}{}
	}
	for _, role := range expected {
		if _, ok := roleSet[role]; ok {
			return true
		}
	}
	return false
}
