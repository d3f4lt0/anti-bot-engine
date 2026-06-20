# 🛡️ Anti-Bot Mitigation Engine

> High-performance, low-latency middleware stack for Go — atomic rate limiting, entropy-based burst detection, and honeypot trapping backed by Redis.

![Go](https://img.shields.io/badge/Go-1.22-00ADD8?style=flat-square&logo=go)
![Redis](https://img.shields.io/badge/Redis-7-DC382D?style=flat-square&logo=redis)
![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?style=flat-square&logo=docker)
![License](https://img.shields.io/badge/License-MIT-green?style=flat-square)

---

## Overview

Modern bots are sophisticated — they rotate IPs, spoof headers, and mimic human timing. Standard rate limiters alone are insufficient. This engine layers three complementary defenses into a single composable Go middleware stack, designed to operate at sub-millisecond overhead per request.

**Author:** [d3f4lt0](https://github.com/d3f4lt0)

---

## Architecture

```
Incoming Request
       │
       ▼
┌──────────────────┐
│   Honeypot       │  Layer 1 — Path-based instant ban
│   Middleware     │  Traps automated scanners probing
│                  │  internal/admin/debug endpoints
└────────┬─────────┘
         │ clean
         ▼
┌──────────────────┐
│  Burst Detector  │  Layer 2 — Entropy analysis
│  Middleware      │  Flags requests with stddev < threshold
│                  │  (zero jitter = bot signature)
└────────┬─────────┘
         │ human-like
         ▼
┌──────────────────┐
│  Rate Limiter    │  Layer 3 — Token Bucket via Lua+Redis
│  Middleware      │  Atomic per-client token management
│                  │  with precise Retry-After headers
└────────┬─────────┘
         │ allowed
         ▼
    Your Handler
```

Each layer operates independently. A request flagged by any layer is terminated early — the subsequent layers never execute.

---

## Technical Details

### Layer 1 — Honeypot Trapping

Real users never hit `/api/v1/internal/*`, `/.env`, `/wp-admin/`, or `/admin/`. Automated scanners always do — they enumerate known paths regardless of the application stack.

**Design decisions:**
- Returns `404 Not Found` instead of `403 Forbidden` — does not telegraph the ban, prevents adaptive evasion
- Instantly writes a `ban:{clientID}` key to Redis with configurable TTL
- Logs the hit (IP, path, User-Agent) for forensic analysis
- All subsequent requests from the banned client are rejected at Layer 1

### Layer 2 — Burst Entropy Detection

Bots operating at fixed polling intervals (e.g., exactly `1000ms`) produce near-zero timing variance. This layer measures the **standard deviation of inter-request intervals** using a Redis ZSET sliding window.

**Why ZSET:**
- Stores timestamps as scores — range queries (`ZRANGE`) are O(log N)
- `ZREMRANGEBYRANK` trims the window atomically
- TTL-based cleanup prevents unbounded memory growth

**Detection logic:**
```
intervals = [t2-t1, t3-t2, ..., tN-t(N-1)]
stddev(intervals) < StddevMin → bot → ban
```

**Empirical thresholds:**

| Client type         | Interval stddev |
|---------------------|-----------------|
| Human (normal)      | 800ms – 5000ms  |
| Human (fast clicks) | 150ms – 400ms   |
| Bot with jitter     | 30ms – 80ms     |
| Bot no jitter       | < 5ms           |

Default `StddevMin: 50ms` — catches fixed-interval bots, passes fast human interaction.

### Layer 3 — Token Bucket (Lua + Redis)

Classic token bucket algorithm, but implemented as an **atomic Lua script** executed server-side within Redis.

**Why Lua:**
- Redis executes Lua scripts atomically — no `WATCH`/`MULTI`/`EXEC` overhead
- Single network round-trip per request (via `EVALSHA` with cached SHA1)
- Eliminates TOCTOU race conditions under high concurrency

**Script flow:**
```
1. Read current tokens + last_refill timestamp
2. Compute elapsed time → calculate new tokens (capped at max)
3. If tokens < cost → return {0, retry_ms}
4. Deduct cost → write back with PX TTL → return {1, 0}
```

**TTL strategy:** Keys expire at `2 × (max_tokens / refill_rate)` seconds — inactive clients are garbage collected automatically.

---

## Project Structure

```
anti-bot-engine/
├── cmd/
│   └── server/
│       └── main.go                  # Entrypoint, middleware wiring
├── internal/
│   ├── middleware/
│   │   ├── ratelimiter.go           # Token bucket middleware
│   │   ├── burst_detector.go        # Entropy analysis middleware
│   │   └── honeypot.go              # Path trap middleware
│   ├── redis/
│   │   ├── client.go                # Connection + SCRIPT LOAD
│   │   └── scripts/
│   │       └── token_bucket.lua     # Atomic Lua script
│   └── config/
│       └── config.go
├── test/
│   └── simulate.sh                  # Integration test simulator
├── Dockerfile
├── docker-compose.yml
├── go.mod
└── README.md
```

---

## Setup & Usage

### Prerequisites

- Docker + Docker Compose
- Go 1.22+ (for local dev)

### Run with Docker

```bash
# Clone
git clone https://github.com/d3f4lt0/anti-bot-engine.git
cd anti-bot-engine

# Build and start (app + Redis)
docker compose up --build -d

# Verify both containers are healthy
docker compose ps
```

### Run locally

```bash
# Start Redis
docker run -d -p 6379:6379 redis:7-alpine

# Run the engine
REDIS_ADDR=localhost:6379 go run ./cmd/server
```

### Configuration

Edit `main.go` to tune the middleware stack:

```go
// Token Bucket
middleware.RateLimiterConfig{
    MaxTokens:  10,    // burst capacity
    RefillRate: 2,     // tokens/sec sustained rate
    Cost:       1,     // cost per request
}

// Burst Detector
middleware.BurstConfig{
    WindowSize: 20,    // timestamps to track per client
    MinSamples: 5,     // requests before scoring begins
    StddevMin:  50,    // ms — below this = bot
    BanTTL:     600,   // seconds to ban flagged client
}

// Honeypot
middleware.HoneypotConfig{
    BanTTL: 3600,      // seconds (1 hour)
}
```

---

## Integration Tests

The simulator script sends two traffic profiles against the live engine and demonstrates all three detection layers:

```bash
chmod +x test/simulate.sh
./test/simulate.sh
```

**What it simulates:**

| Profile | IP | Behavior | Expected outcome |
|---|---|---|---|
| Legit human | `10.0.0.1` | 200–800ms random jitter | All `200 OK` |
| Bot | `10.0.0.2` | Exact `1000ms` intervals | `403` after 5 samples |
| Scanner | `10.0.0.3` | Hits `/api/v1/internal/` | Instant ban, `404` → `403` |

**Watch live logs in parallel:**

```bash
docker compose logs -f app
```

**Expected output:**

```
[HUMAN] Starting legit user simulation (10 requests, 200-800ms jitter)
  [req 1]  → 200 OK
  [req 2]  → 200 OK
  ...
  [req 10] → 200 OK

[BOT] Starting bot simulation (15 requests, exact 1000ms interval)
  [req 1]  → 200 allowed
  [req 2]  → 200 allowed
  [req 3]  → 200 allowed
  [req 4]  → 200 allowed
  [req 5]  → 403 BURST BANNED ✓

[HONEYPOT] Probing internal endpoint
  → 404 (client banned silently) ✓
  → 403 (banned client hits real endpoint)
```

---

## Middleware Execution Order

Order is intentional and matters for performance:

1. **Honeypot first** — cheapest check, single Redis key lookup, eliminates scanners immediately
2. **Burst detector second** — ZSET window analysis, catches timing-based automation
3. **Rate limiter last** — most complex (Lua script), only runs on traffic that passed layers 1 & 2

---

## Extension Points

| Feature | Where to add |
|---|---|
| JA3 TLS fingerprinting | Nginx/Caddy layer before Go; pass fingerprint as header |
| Behavioral scoring (mouse entropy) | New middleware reading JS-injected timing headers |
| IP reputation lookup | `extractClientID` — enrich with threat intel API |
| Admin dashboard | Redis keys expose all ban/burst/hit data directly |
| Prometheus metrics | Instrument `runTokenBucket` + burst/honeypot handlers |

---

## License

MIT © [d3f4lt0](https://github.com/d3f4lt0)
