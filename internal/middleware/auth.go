package middleware

import (
	"errors"
	"gin-learn/internal/util"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

var UnauthorizedError = errors.New("authorization")

const ctxUserID = "X-User-ID"

func UserID(ctx *gin.Context) int64 {
	return ctx.GetInt64(ctxUserID)
}

func extractBearerToken(manager *util.Manager, c *gin.Context) (int64, error) {
	authHeader := c.Request.Header.Get("Authorization")
	if authHeader == "" {
		return 0, UnauthorizedError
	}

	bearerToken := strings.Split(authHeader, " ")
	if len(bearerToken) != 2 {
		return 0, UnauthorizedError
	}
	token := bearerToken[1]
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
