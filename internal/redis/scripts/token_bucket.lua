-- token_bucket.lua
-- KEYS[1] = ratelimit:{client_id}:tokens
-- KEYS[2] = ratelimit:{client_id}:last_refill
-- ARGV[1] = max_tokens
-- ARGV[2] = refill_rate (tokens/sec)
-- ARGV[3] = now (unix ms)
-- ARGV[4] = cost (usually 1)

local max_tokens    = tonumber(ARGV[1])
local refill_rate   = tonumber(ARGV[2])
local now           = tonumber(ARGV[3])
local cost          = tonumber(ARGV[4])

local last_refill   = tonumber(redis.call("GET", KEYS[2])) or now
local tokens        = tonumber(redis.call("GET", KEYS[1])) or max_tokens

-- refill based on elapsed time
local elapsed       = (now - last_refill) / 1000.0
local new_tokens    = math.min(max_tokens, tokens + (elapsed * refill_rate))

if new_tokens < cost then
    local retry_ms = math.ceil((cost - new_tokens) / refill_rate * 1000)
    return {0, retry_ms}   -- blocked, retry_after_ms
end

new_tokens = new_tokens - cost

local ttl_ms = math.ceil(max_tokens / refill_rate * 2000)
redis.call("SET", KEYS[1], new_tokens,   "PX", ttl_ms)
redis.call("SET", KEYS[2], now,          "PX", ttl_ms)

return {1, 0}  -- allowed
