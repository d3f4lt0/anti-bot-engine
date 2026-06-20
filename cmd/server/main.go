package main

import (
	"log"
	"net/http"

	"anti-bot-engine/internal/middleware"
	rdb "anti-bot-engine/internal/redis"
)

func main() {
	if err := rdb.Init(); err != nil {
		log.Fatalf("redis init failed: %v", err)
	}

	rateCfg := middleware.RateLimiterConfig{
		MaxTokens:  10,
		RefillRate: 2, // 2 tokens/sec
		Cost:       1,
	}

	burstCfg := middleware.BurstConfig{
		WindowSize: 20,
		MinSamples: 5,
		StddevMin:  50, // ms
		BanTTL:     600,
	}

	honeyCfg := middleware.HoneypotConfig{
		BanTTL: 3600,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/check", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})

	handler := middleware.Honeypot(honeyCfg)(
		middleware.BurstDetector(burstCfg)(
			middleware.RateLimiter(rateCfg)(mux),
		),
	)

	log.Println("anti-bot engine listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", handler))
}
