# Environment Switching Guide

## Quick Reference

### Current Setup
- **Local Development**: Uses Firestore Emulator (no credentials needed)
- **Production**: Uses real Google Cloud Firestore (requires credentials)

## How to Switch

### Method 1: Interactive Script (Recommended)
```bash
./switch_env.sh
```

### Method 2: Manual
```bash
# For Local Development
cp .env.local.template .env
docker compose restart server workers

# For Production
cp .env.prod.template .env
# Edit .env to add your PROJECT_ID
# Ensure .env.json exists with credentials
docker compose restart server workers
```

## Viewing Data

### Local (Simulator)
- **Firestore UI**: http://localhost:4000/firestore
- **Project**: `event-driven-core-banking`
- **Data Location**: `./firebase-data` (persisted locally)

### Production
- **Firebase Console**: https://console.firebase.google.com
- **Select your project**
- Navigate to Firestore Database

## Important Files

| File | Purpose | Tracked in Git? |
|------|---------|----------------|
| `.env` | Active configuration | ❌ No (gitignored) |
| `.env.local.template` | Local config template | ✅ Yes |
| `.env.prod.template` | Production config template | ✅ Yes |
| `.env.json` | Service account credentials | ❌ No (gitignored) |
| `firebase-data/` | Local emulator data | ❌ No (gitignored) |

## Troubleshooting

### Data not showing in UI?
1. Check you're viewing the correct project: `event-driven-core-banking`
2. Wait 2-3 seconds for workers to process events
3. Refresh the Firestore UI page

### Can't connect to production?
1. Verify `.env.json` exists and is valid
2. Check `PROJECT_ID` in `.env` matches your Google Cloud project
3. Ensure `FIRESTORE_EMULATOR_HOST` is NOT set in `.env`
