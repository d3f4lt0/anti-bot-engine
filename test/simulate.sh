#!/usr/bin/env bash
# Integration test: legit user vs bot
# Usage: ./test/simulate.sh

BASE="http://localhost:8080"
ENDPOINT="$BASE/api/check"
HONEYPOT="$BASE/api/v1/internal/users"

GREEN='\033[0;32m'
RED='\033[0;31m'
YELLOW='\033[1;33m'
NC='\033[0m'

log() { echo -e "$1$2${NC}"; }

simulate_human() {
  log $GREEN "\n[HUMAN] Starting legit user simulation (10 requests, 200-800ms jitter)"
  for i in $(seq 1 10); do
    STATUS=$(curl -s -o /dev/null -w "%{http_code}" \
      -H "X-Real-IP: 10.0.0.1" \
      -H "User-Agent: Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)" \
      "$ENDPOINT")

    if [ "$STATUS" == "200" ]; then
      log $GREEN "  [req $i] → $STATUS OK"
    else
      log $RED "  [req $i] → $STATUS BLOCKED"
    fi

    DELAY=$(awk 'BEGIN{srand(); printf "%.3f", 0.2 + rand()*0.6}')
    sleep $DELAY
  done
}

simulate_bot() {
  log $RED "\n[BOT] Starting bot simulation (15 requests, exact 1000ms interval)"
  for i in $(seq 1 15); do
    STATUS=$(curl -s -o /dev/null -w "%{http_code}" \
      -H "X-Real-IP: 10.0.0.2" \
      -H "User-Agent: python-requests/2.31.0" \
      "$ENDPOINT")

    if [ "$STATUS" == "200" ]; then
      log $YELLOW "  [req $i] → $STATUS allowed"
    elif [ "$STATUS" == "429" ]; then
      log $RED "  [req $i] → $STATUS RATE LIMITED"
    elif [ "$STATUS" == "403" ]; then
      log $RED "  [req $i] → $STATUS BURST BANNED ✓"
    fi

    sleep 1.000
  done
}

simulate_honeypot() {
  log $YELLOW "\n[HONEYPOT] Probing internal endpoint"
  STATUS=$(curl -s -o /dev/null -w "%{http_code}" \
    -H "X-Real-IP: 10.0.0.3" \
    "$HONEYPOT")

  if [ "$STATUS" == "404" ]; then
    log $RED "  → $STATUS (client banned silently) ✓"
  fi

  log $YELLOW "[HONEYPOT] Follow-up request from banned IP:"
  STATUS=$(curl -s -o /dev/null -w "%{http_code}" \
    -H "X-Real-IP: 10.0.0.3" \
    "$ENDPOINT")
  log $RED "  → $STATUS (banned client hits real endpoint)"
}

simulate_human
simulate_bot
simulate_honeypot

log $GREEN "\n[DONE] Check app logs: docker compose logs app"
