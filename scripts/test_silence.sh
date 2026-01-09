#!/bin/bash

# 1. Create Account
echo "Creating Account for Silence Test..."
# Extract ID using sed (removing jq dependency)
ID=$(curl -s -X POST http://localhost:8080/accounts -H "Content-Type: application/json" -d '{"owner": "Sleeper", "cmd_id": "silence-init-1"}' | sed -E 's/.*"id":"([^"]+)".*/\1/')
echo "Account ID: $ID"

# 2. Deposit Funds (Active)
echo "Depositing Funds..."
curl -s -X POST http://localhost:8080/accounts/$ID/deposit -H "Content-Type: application/json" -d '{"amount": 50000, "cmd_id": "silence-dep-1"}' > /dev/null

# 3. Wait for Silence Threshold ( > 5 seconds )
echo "Waiting 6 seconds for Silence Rule..."
sleep 6

# 4. Trigger Burst (3 transfers rapidly)
# Note: Just 3 transfers is NOT enough for Velocity Rule (>3).
# But (Silence Broken) + (Velocity > 3) -> CRITICAL.
# If we just do Velocity=3 (Threshold=3), it might not trigger Velocity Fraud alone.
# But let's trigger High Velocity anyway to ensure the Combined Rule hits.
echo "Waking up with BURST (4 transfers)..."

for i in {1..4}
do
   echo "Transfer $i..."
   TO_ID=$(uuidgen)
   RES=$(curl -s -X POST http://localhost:8080/transfers -H "Content-Type: application/json" -d "{\"from\": \"$ID\", \"to\": \"$TO_ID\", \"amount\": 10, \"cmd_id\": \"silence-tx-$i\"}")
   echo "$RES" | grep "error" && echo "Transaction Failed (Expected if Frozen)"
   sleep 0.1
done

# 5. Check Status
echo "Waiting for Projections (10s)..."
sleep 10
echo "Checking Account Status (Expecting IsFrozen=true due to Burst after Silence)..."
curl -s http://localhost:8080/accounts/$ID
echo "" # Newline
