package middleware

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	rdb "anti-bot-engine/internal/redis"
)

var honeypotPaths = []string{
	"/api/v1/internal/",
	"/admin/",
	"/.env",
	"/wp-admin/",
	"/api/debug/",
}

type HoneypotConfig struct {
	BanTTL int // seconds
}

func Honeypot(cfg HoneypotConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isHoneypotPath(r.URL.Path) {
				clientID := extractClientID(r)
				ctx := r.Context()

				log.Printf("[HONEYPOT] client=%s path=%s ua=%s",
					clientID, r.URL.Path, r.Header.Get("User-Agent"))

				recordHoneypotHit(ctx, clientID)
				banClient(ctx, clientID, cfg.BanTTL)

				// respond like a real server — don't telegraph the trap
				http.Error(w, "not found", http.StatusNotFound)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func isHoneypotPath(path string) bool {
	for _, trap := range honeypotPaths {
		if strings.HasPrefix(path, trap) {
			return true
		}
	}
	return false
}

func recordHoneypotHit(ctx context.Context, clientID string) {
	key := fmt.Sprintf("honeypot:hits:%s", clientID)
	rdb.Client.Incr(ctx, key)
	rdb.Client.Expire(ctx, key, 24*time.Hour)
}
