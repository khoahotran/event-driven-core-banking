#!/bin/bash

# 1. Create Account
echo "Creating Account for Fraud Test..."
# Extract ID using sed
ID=$(curl -s -X POST http://localhost:8080/accounts -H "Content-Type: application/json" -d '{"owner": "BadActor", "cmd_id": "fraud-init-1"}' | sed -E 's/.*"id":"([^"]+)".*/\1/')
echo "Account ID: $ID"

# 2. Deposit Funds
echo "Depositing Funds..."
curl -s -X POST http://localhost:8080/accounts/$ID/deposit -H "Content-Type: application/json" -d '{"amount": 10000, "cmd_id": "fraud-dep-1"}' > /dev/null

# 3. Trigger Velocity Rule ( > 3 tx in 10s )
echo "Starting Velocity Attack (5 transfers rapidly)..."

for i in {1..5}
do
   echo "Transfer $i..."
   # Transfer to a random UUID (simulation)
   TO_ID=$(uuidgen)
   RES=$(curl -s -X POST http://localhost:8080/transfers -H "Content-Type: application/json" -d "{\"from\": \"$ID\", \"to\": \"$TO_ID\", \"amount\": 10, \"cmd_id\": \"fraud-tx-$i\"}")
   
   echo "$RES" | grep "error" && echo "Transaction Failed (Expected if Frozen)"
   sleep 0.1
done

# 4. Check Status
echo "Waiting for Fraud Worker & Projections (10s)..."
sleep 10
echo "Checking Account Status..."
curl -s http://localhost:8080/accounts/$ID
echo ""
