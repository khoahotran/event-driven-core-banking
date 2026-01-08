#!/bin/bash
# Quick switch script for environment configuration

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
        cp .env.local.template .env
        echo "✅ Switched to LOCAL (Simulator)"
        echo "⚠️  Run: docker compose down && docker compose up -d"
        ;;
    2)
        if [ ! -f .env.prod.template ]; then
            echo "⚠️  Creating .env.prod.template..."
            cat > .env.prod.template << 'EOF'
# Production Configuration
PROJECT_ID=your-production-project-id
GOOGLE_APPLICATION_CREDENTIALS=/app/.env.json
EOF
        fi
        cp .env.prod.template .env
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
