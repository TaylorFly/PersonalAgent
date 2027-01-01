package middleware

import (
	"errors"
	"net/http"
	"strings"
	"swift/internal/util"

	"github.com/gin-gonic/gin"
)

var UnauthorizedError = errors.New("authorization")

const ctxUserID = "X-User-ID"

func UserID(ctx *gin.Context) int64 {
	return ctx.GetInt64(ctxUserID)
}

func extractBearerToken(manager *util.Manager, c *gin.Context) (int64, error) {
	token, ok := strings.CutPrefix(c.Request.Header.Get("Authorization"), "Bearer ")
	if !ok || token == "" {
		return 0, UnauthorizedError
	}
	id, err := manager.Verify(token)
	if err != nil {
		return 0, UnauthorizedError
	}
	return id, nil
}

func JWTAuth(manager *util.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		userId, err := extractBearerToken(manager, c)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{})
			return
		}
		c.Set(ctxUserID, userId)
		c.Next()
	}
}
