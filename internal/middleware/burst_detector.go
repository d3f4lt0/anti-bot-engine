package middleware

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
	rdb "anti-bot-engine/internal/redis"
)

type BurstConfig struct {
	WindowSize int     // max timestamps to keep per client
	MinSamples int     // min requests before scoring
	StddevMin  float64 // ms — below this = bot (too regular)
	BanTTL     int     // seconds to ban flagged client
}

func BurstDetector(cfg BurstConfig) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			clientID := extractClientID(r)
			ctx := r.Context()

			if banned, _ := isBanned(ctx, clientID); banned {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}

			nowMs := float64(time.Now().UnixMilli())
			key := fmt.Sprintf("burst:%s:timestamps", clientID)

			pipe := rdb.Client.Pipeline()
			pipe.ZAdd(ctx, key, redis.Z{Score: nowMs, Member: fmt.Sprintf("%f", nowMs)})
			pipe.ZRemRangeByRank(ctx, key, 0, int64(-cfg.WindowSize-1))
			pipe.Expire(ctx, key, 60*time.Second)
			pipe.Exec(ctx)

			timestamps, err := rdb.Client.ZRangeWithScores(ctx, key, 0, -1).Result()
			if err != nil || len(timestamps) < cfg.MinSamples {
				next.ServeHTTP(w, r)
				return
			}

			intervals := make([]float64, 0, len(timestamps)-1)
			for i := 1; i < len(timestamps); i++ {
				intervals = append(intervals, timestamps[i].Score-timestamps[i-1].Score)
			}

			stddev := stdDev(intervals)

			if stddev < cfg.StddevMin {
				banClient(ctx, clientID, cfg.BanTTL)
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func stdDev(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	var sum float64
	for _, v := range vals {
		sum += v
	}
	mean := sum / float64(len(vals))

	var variance float64
	for _, v := range vals {
		diff := v - mean
		variance += diff * diff
	}
	variance /= float64(len(vals))
	return math.Sqrt(variance)
}

func banClient(ctx context.Context, clientID string, ttl int) {
	key := fmt.Sprintf("ban:%s", clientID)
	rdb.Client.Set(ctx, key, 1, time.Duration(ttl)*time.Second)
}

func isBanned(ctx context.Context, clientID string) (bool, error) {
	key := fmt.Sprintf("ban:%s", clientID)
	res, err := rdb.Client.Exists(ctx, key).Result()
	return res > 0, err
}
