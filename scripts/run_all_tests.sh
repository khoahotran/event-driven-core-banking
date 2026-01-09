#!/bin/bash

# Run all verification scripts in order
# Ensure clean state if possible, or just run them

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

echo "=== 1. System Verification (Alice & Bob) ==="
"$SCRIPT_DIR/verify_system.sh"
if [ $? -ne 0 ]; then
    echo "verify_system.sh FAILED"
    exit 1
fi
echo "verify_system.sh PASSED"
echo ""

echo "=== 2. Fraud Test (BadActor - Velocity) ==="
"$SCRIPT_DIR/test_fraud.sh"
if [ $? -ne 0 ]; then
    echo "test_fraud.sh FAILED"
    exit 1
fi
echo "test_fraud.sh PASSED"
echo ""

echo "=== 3. Silence Test (Sleeper - Burst) ==="
"$SCRIPT_DIR/test_silence.sh"
if [ $? -ne 0 ]; then
    echo "test_silence.sh FAILED"
    exit 1
fi
echo "test_silence.sh PASSED"
echo ""

echo "ALL TESTS PASSED."
