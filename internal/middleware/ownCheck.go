package middleware

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

type OwnerChecker interface {
	IsOwnedBot(ctx context.Context, botID, userID int64) bool
}

const ctxBotID = "X-Bot-ID"

func BotID(ctx *gin.Context) int64 {
	return ctx.GetInt64(ctxBotID)
}

// BotOwner 校验路径里的 bot 是否属于当前用户，通过后把 botID 塞进 context。
// handler 里用 BotID(c) 取，拿到的必然是已通过归属校验的 id。
func BotOwner(check OwnerChecker) gin.HandlerFunc {
	return func(c *gin.Context) {
		userID := UserID(c)
		botID, err := strconv.ParseInt(c.Param("bot_id"), 10, 64)
		if err != nil || botID <= 0 {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "bot_id 需要是数字"})
			return
		}

		if !check.IsOwnedBot(c.Request.Context(), botID, userID) {
			c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "bot 不存在"}) // 不区分"不存在"和"不是你的"
			return
		}
		c.Set(ctxBotID, botID)
		c.Next()
	}
}
