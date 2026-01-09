# Event-Driven Core Banking (Firestore Edition)

A high-performance, event-driven core banking system built with Go, leveraging **Event Sourcing** and **CQRS** patterns. This version supports **Google Cloud Firestore** as the backend for scalability and real-time capabilities.

## 📚 **[→ Đọc Documentation Chi Tiết](docs/README.md)**

**Quick Links:**
- 🏗️ [Architecture Overview](docs/ARCHITECTURE_OVERVIEW.md) - Hiểu tổng quan hệ thống
- 💼 [Domain Layer](docs/DOMAIN_LAYER.md) - Business logic từng dòng code
- ⚙️ [Application Layer](docs/APPLICATION_LAYER.md) - Command handlers & orchestration
- 🗄️ [Infrastructure Layer](docs/INFRASTRUCTURE_LAYER.md) - Firestore implementation
- 🚀 [Quick Start Guide](docs/QUICK_START.md) - Bắt đầu đọc từ đâu?

---

## 🚀 Key Features

### 1. Core Banking Operations
- **Account Management**: Create accounts with initial validation.
- **Transactions**: Deposit and Withdraw funds with Optimistic Concurrency Control (OCC).
- **Transfers**: Distributed Saga pattern to handle `Debit A -> Credit B` ensuring consistency across aggregates.

### 2. Architecture Patterns
- **Event Sourcing**: The single source of truth is the append-only log of events (`AccountOpened`, `MoneyDeposited`, etc.). State is derived by replaying events.
- **CQRS (Command Query Responsibility Segregation)**: 
    - **Write Side**: `EventStore` (Firestore Transactions).
    - **Read Side**: `ProjectionRepository` (Firestore `accounts` collection) for fast O(1) reads.
- **Snapshotting**: Optimization to prevent replaying thousands of events. Snapshots are taken every 100 versions.

### 3. Fraud Detection Engine (Real-time)
- **Velocity Rules**: Detects high-frequency transactions (e.g., >3 tx in 10s).
- **Burst + Silence**: Detects sudden activity after a dormant period.
- **Action**: Automatically **freezes** the account triggers alerts (`FraudDetectedTotal` metric).

### 4. Observability
- **Structured Logging**: JSON-formatted logs via `log/slog` for easy parsing.
- **Metrics**: Prometheus instrumentation (`/metrics`) tracking business volume and fraud stats.
- **Tracing**: Request ID propagation.

---

## 🛠 Technology Stack

- **Language**: Go 1.23+
- **Database**: Google Cloud Firestore (NoSQL)
    - *Why?* Atomic transactions, real-time listeners (`onSnapshot`), and massive scalability.
- **API**:
    - **REST**: Gin Framework.
    - **GraphQL**: `gqlgen` (Go-native GraphQL).
- **Monitoring**: Prometheus.
- **Containerization**: Docker & Docker Compose.

---

## 📂 Project Structure

```text
/cmd
  /server         # Main API Server (REST + GraphQL)
  /workers        # Background Workers (Saga, Projections, Fraud)
/internal
  /api            # Request Handlers (Gin) & GraphQL Resolvers
  /application    # Business Logic (Service Layer, Sagas)
  /domain         # Pure Domain Logic (Aggregates, Events)
  /infrastructure # Implementation details
    /firestore    # Firestore EventStore & Repositories
    /monitoring   # Prometheus Metrics
  /config         #/ Centralized Configuration
```

---

## 🚀 How to Run

### Prerequisites
- Docker & Docker Compose
- Go 1.23+ (optional, if running locally without Docker)
- Google Cloud Credentials (`.env.json`) OR use the **Firestore Emulator**.

### 1. Quick Start (Docker)

The easiest way to run the system. This starts the **Server**, **Workers**, **Firestore Emulator**, and **Prometheus**.

```bash
# Note: Use 'docker compose' (v2) or 'docker-compose' (v1) depending on your install
docker compose up --build
```

- **API URL**: `http://localhost:8080`
- **Prometheus**: `http://localhost:9090`
- **Firestore UI**: `http://localhost:4000/firestore`

### 2. Run Tests

```bash
# Run all verification tests
./scripts/run_all_tests.sh

# Individual tests
./scripts/verify_system.sh    # Basic functionality
./scripts/test_fraud.sh        # Fraud detection
./scripts/test_silence.sh      # Silence + burst detection
./scripts/load_test.sh         # Load testing
```

### 3. Manual Setup (Local Development)

If you want to run Go service locally against the Dockerized Emulator:

**Step A: Start Emulator**
```bash
docker compose up -d firestore-emulator
```

**Step B: Export Env Vars**
```bash
export FIRESTORE_EMULATOR_HOST="localhost:8000"
export PROJECT_ID="event-driven-core-banking"
```

**Step C: Run Services**
```bash
# Terminal 1: API Server
go run cmd/server/main.go

# Terminal 2: Workers
go run cmd/workers/main.go
```

### 3. Visualizing Data (Firebase UI)

Once the system is running via Docker Compose, you can view the **Firestore Database** visually:

- **URL**: `http://localhost:4000/firestore`
- **What you can do**:
  - View all collections (`accounts`, `events`, etc.).
  - Manually add/edit/delete documents.
  - Watch real-time updates as you run tests.

### 4. Data Persistence

Data is persisted to the `./firebase-data` directory on your host machine.
- **Save**: Data is exported automatically when the emulator container stops (gracefully).
- **Load**: Data is imported automatically on startup.

### 5. Switching Environments (Local vs. Production)

**Easy Method: Use the Switcher Script**

```bash
./scripts/switch_env.sh
```

This interactive script will help you switch between:
- **Local Simulator** (for development)
- **Production** (real Google Cloud Firestore)

**Manual Method:**

The system uses a `.env` file to determine which environment to connect to.

#### Option A: Local Simulator (Default)
```bash
cp .env.local.template .env
docker compose restart server workers
```

Your `.env` will contain:
```bash
FIRESTORE_EMULATOR_HOST=firestore-emulator:8000
PROJECT_ID=event-driven-core-banking
```

#### Option B: Production (Real Firebase)
1. Download your Service Account JSON as `.env.json`
2. Update `.env.prod.template` with your real project ID
3. Switch:
```bash
cp .env.prod.template .env
docker compose restart server workers
```

Your `.env` will contain:
```bash
PROJECT_ID=your-production-project-id
GOOGLE_APPLICATION_CREDENTIALS=/app/.env.json
# No FIRESTORE_EMULATOR_HOST
```

**Important Notes:**
- `.env` is gitignored - safe to modify locally
- Templates (`.env.*.template`) are tracked in git
- Never commit `.env.json` (credentials)

---

## 📡 API Reference

### REST API

#### Create Account
```bash
curl -X POST http://localhost:8080/accounts \
  -H "Content-Type: application/json" \
  -d '{"owner": "Alice", "cmd_id": "req-1"}'
```
**Output**: `{"id": "uuid-string"}`

#### Deposit Funds
```bash
curl -X POST http://localhost:8080/accounts/{id}/deposit \
  -H "Content-Type: application/json" \
  -d '{"amount": 1000, "cmd_id": "req-2"}'
```

#### Transfer Funds (Triggers Saga)
```bash
curl -X POST http://localhost:8080/transfers \
  -H "Content-Type: application/json" \
  -d '{"from": "{id_A}", "to": "{id_B}", "amount": 100, "cmd_id": "req-3"}'
```

### GraphQL API

**Endpoint**: `http://localhost:8080/graphql`
**Playground**: `http://localhost:8080/playground`

#### Query Account
```graphql
query {
  account(id: "{id}") {
    id
    owner
    balance
    isFrozen
  }
}
```

---

## 📊 Outputs & Monitoring

### Metrics (Prometheus)
Access `http://localhost:9090`. Key metrics:
- `banking_money_in_total`: Total amount deposited.
- `banking_money_out_total`: Total amount withdrawn.
- `banking_fraud_detected_total`: Count of fraud alerts.
- `http_request_duration_seconds`: API Latency distribution.

### Logs
Logs are output to `stdout` in JSON format for easy ingestion by log collectors (e.g., Fluentd, Cloud Logging).

```json
{"time":"...","level":"INFO","msg":"Command processed","command_id":"...","aggregate_id":"..."}
{"time":"...","level":"ERROR","msg":"Failed to save snapshot","error":"..."}
```
