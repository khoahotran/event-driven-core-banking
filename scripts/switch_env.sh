#!/bin/bash
# Quick switch script for environment configuration

# Get script directory and project root
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

cd "$PROJECT_ROOT"

echo "🔄 Environment Switcher"
echo "======================="
echo ""
echo "Current environment:"
if [ -f .env ]; then
    if grep -q "FIRESTORE_EMULATOR_HOST" .env; then
        echo "✅ LOCAL (Simulator)"
    else
        echo "🌐 PRODUCTION (Real Firebase)"
    fi
else
    echo "❌ No .env file found"
fi
echo ""
echo "Select environment:"
echo "1) Local Simulator (Development)"
echo "2) Production (Real Firebase)"
echo "3) Cancel"
echo ""
read -p "Enter choice [1-3]: " choice

case $choice in
    1)
        if [ ! -f config/.env.local.template ]; then
            echo "❌ config/.env.local.template not found!"
            exit 1
        fi
        cp config/.env.local.template .env
        echo "✅ Switched to LOCAL (Simulator)"
        echo "⚠️  Run: docker compose down && docker compose up -d"
        ;;
    2)
        if [ ! -f config/.env.prod.template ]; then
            echo "⚠️  Creating config/.env.prod.template..."
            cat > config/.env.prod.template << 'EOF'
# Production Configuration
PROJECT_ID=your-production-project-id
GOOGLE_APPLICATION_CREDENTIALS=/app/.env.json
EOF
        fi
        cp config/.env.prod.template .env
        echo "✅ Switched to PRODUCTION"
        echo "⚠️  Make sure you have:"
        echo "   1. Updated PROJECT_ID in .env"
        echo "   2. Downloaded .env.json credentials"
        echo "⚠️  Run: docker compose down && docker compose up -d"
        ;;
    3)
        echo "Cancelled"
        exit 0
        ;;
    *)
        echo "❌ Invalid choice"
        exit 1
        ;;
esac
