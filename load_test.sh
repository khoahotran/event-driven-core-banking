#!/bin/bash

BASE_URL="http://localhost:8080"
COUNT=10
echo "Starting Load Test: Creating $COUNT accounts..."

start_time=$(date +%s%3N)

for i in $(seq 1 $COUNT); do
  CMD_ID="bench-$i-$(date +%s)"
  # Run in background to simulate concurrency? Or sequence for latency check?
  # Let's do sequence first to check individual latency.
  curl -s -X POST "$BASE_URL/accounts" \
    -H "Content-Type: application/json" \
    -d "{\"owner\": \"User$i\", \"cmd_id\": \"$CMD_ID\"}" &
done

wait

end_time=$(date +%s%3N)
elapsed=$((end_time - start_time))
echo "Created $COUNT accounts in ${elapsed}ms"
echo "Average: $((elapsed / COUNT)) ms/req"
