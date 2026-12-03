package middleware

import (
	"errors"
	"log/slog"
	"net/http"

	"shadmin/domain"
	"shadmin/internal/constants"

	"github.com/gin-gonic/gin"
)

type AuthorizationMiddleware struct {
	Checker domain.PermissionChecker
}

func NewAuthorizationMiddleware(checker domain.PermissionChecker) *AuthorizationMiddleware {
	return &AuthorizationMiddleware{
		Checker: checker,
	}
}

func (m *AuthorizationMiddleware) CheckAPIPermission() gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := c.GetString(constants.UserID)

		path := c.Request.URL.Path
		method := c.Request.Method

		hasPermission, err := m.Checker.CheckPermission(c.Request.Context(), userID, path, method)
		if err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, domain.ErrAuthorizationUnavailable) {
				status = http.StatusServiceUnavailable
			} else {
				slog.Error("API 权限检查失败", "user_id", userID, "method", method, "path", path, "error", err)
			}
			c.JSON(status, domain.RespError("权限检查失败"))
			c.Abort()
			return
		}

		if !hasPermission {
			slog.Warn("API 权限不足", "user_id", userID, "method", method, "path", path)
			c.JSON(http.StatusForbidden, domain.RespError("权限不足"))
			c.Abort()
			return
		}

		c.Next()
	}
}
