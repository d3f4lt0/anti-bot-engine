package middleware

import (
	"context"
	"fmt"
	"net/http"
	"time"

	rdb "anti-bot-engine/internal/redis"
)

type RateLimiterConfig struct {
	MaxTokens  float64 // bucket capacity
	RefillRate float64 // tokens/sec
	Cost       float64 // cost per request (usually 1)
}

func RateLimiter(cfg RateLimiterConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			clientID := extractClientID(r)

			allowed, retryMs, err := runTokenBucket(r.Context(), clientID, cfg)
			if err != nil {
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}

			if !allowed {
				w.Header().Set("Retry-After", fmt.Sprintf("%.0f", retryMs/1000))
				w.Header().Set("X-RateLimit-Limit", fmt.Sprintf("%.0f", cfg.MaxTokens))
				http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func runTokenBucket(ctx context.Context, clientID string, cfg RateLimiterConfig) (bool, float64, error) {
	keys := []string{
		fmt.Sprintf("ratelimit:%s:tokens", clientID),
		fmt.Sprintf("ratelimit:%s:last_refill", clientID),
	}

	nowMs := float64(time.Now().UnixMilli())

	result, err := rdb.Client.EvalSha(ctx, rdb.LuaSHA, keys,
		cfg.MaxTokens,
		cfg.RefillRate,
		nowMs,
		cfg.Cost,
	).Slice()

	if err != nil {
		return false, 0, err
	}

	allowed := result[0].(int64) == 1
	retryMs := float64(result[1].(int64))
	return allowed, retryMs, nil
}

func extractClientID(r *http.Request) string {
	if key := r.Header.Get("X-API-Key"); key != "" {
		return "apikey:" + key
	}
	if ip := r.Header.Get("X-Real-IP"); ip != "" {
		return "ip:" + ip
	}
	return "ip:" + r.RemoteAddr
}
