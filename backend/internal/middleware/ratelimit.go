package middleware

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"github.com/YuyingCYY/aurelia/backend/internal/platform/httpx"
)

// RateLimit enforces a Redis-backed per-IP request limit over a fixed time window.
func RateLimit(rdb *redis.Client, prefix string, maxRequests int64, window time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		if rdb == nil {
			c.Next()
			return
		}

		key := fmt.Sprintf("rl:%s:%s", prefix, c.ClientIP())
		ctx := c.Request.Context()

		count, err := rdb.Incr(ctx, key).Result()
		if err != nil {
			// Fail open on transient Redis error so legitimate users are not locked out.
			c.Next()
			return
		}
		if count == 1 {
			_ = rdb.Expire(ctx, key, window).Err()
		}

		if count > maxRequests {
			c.Header("Retry-After", fmt.Sprintf("%d", int(window.Seconds())))
			httpx.Fail(c, http.StatusTooManyRequests, httpx.CodeRateLimited, "too many requests, please try again later")
			c.Abort()
			return
		}

		c.Next()
	}
}
