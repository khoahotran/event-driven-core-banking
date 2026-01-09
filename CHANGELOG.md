# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- Comprehensive documentation (80+ KB)
- Project structure reorganization
- Contributing guidelines
- Environment switching script
- Load testing scripts
- Fraud detection (velocity + silence rules)

## [1.0.0] - 2026-01-10

### Added
- Event Sourcing implementation with Firestore
- CQRS pattern (Command/Query separation)
- Saga pattern for distributed transactions
- Optimistic Concurrency Control
- Idempotency handling
- Snapshot strategy (every 100 events)
- Real-time event listeners
- Background workers (Projection, Saga, Fraud)
- REST API with Gin
- GraphQL API with gqlgen
- Prometheus metrics
- Fraud detection engine
  - Velocity rule (high-frequency transactions)
  - Silence + Burst detection
- Firestore emulator support
- Production Firestore support
- Docker Compose setup
- Comprehensive test suite

### Infrastructure
- Google Cloud Firestore backend
- Firebase Emulator Suite with UI
- Docker containerization
- Prometheus monitoring
- Structured logging (slog)

### Documentation
- Architecture overview
- Domain layer walkthrough
- Application layer details
- Infrastructure layer details
- Quick start guide
- Environment management guide
- Production setup guide
- API documentation

### Testing
- System verification script
- Fraud detection tests
- Load testing script
- Integration tests

## [0.1.0] - Initial Development

### Added
- Basic project structure
- Domain model
- PostgreSQL implementation (later migrated to Firestore)
- Core banking operations (Open, Deposit, Withdraw, Transfer)

---

## Migration Notes

### PostgreSQL → Firestore (v1.0.0)
- Migrated from PostgreSQL to Google Cloud Firestore
- Implemented Firestore transactions for atomicity
- Added real-time listeners for workers
- Improved scalability and real-time capabilities

### Key Changes
- Event Store: PostgreSQL tables → Firestore collections
- Transactions: SQL transactions → Firestore transactions
- Polling: Database polling → Real-time listeners + polling fallback
- Indexes: SQL indexes → Firestore composite indexes

---

## Upgrade Guide

### From PostgreSQL to Firestore

1. **Backup existing data** (if any)
2. **Update dependencies**:
   ```bash
   go get cloud.google.com/go/firestore
   go mod tidy
   ```
3. **Update configuration**:
   - Set `PROJECT_ID`
   - Set `FIRESTORE_EMULATOR_HOST` (local) or `GOOGLE_APPLICATION_CREDENTIALS` (prod)
4. **Rebuild containers**:
   ```bash
   docker compose down
   docker compose up --build
   ```
5. **Create Firestore indexes** (production only)
6. **Run tests**:
   ```bash
   ./scripts/run_all_tests.sh
   ```

---

## Breaking Changes

### v1.0.0
- Complete backend migration from PostgreSQL to Firestore
- Configuration changes (new environment variables)
- Docker Compose structure changes

---

## Deprecations

### v1.0.0
- PostgreSQL support removed
- Old configuration format deprecated

---

## Security

### v1.0.0
- Service account authentication for production
- Idempotency to prevent duplicate transactions
- Optimistic Concurrency Control to prevent race conditions
- Fraud detection to prevent suspicious activities

---

## Performance Improvements

### v1.0.0
- Snapshot strategy reduces event replay overhead
- Real-time listeners reduce polling latency
- Firestore scalability improvements
- Concurrent request handling with retry logic

---

## Known Issues

### v1.0.0
- Saga "lookup not implemented" errors (non-critical, compensation works)
- Firestore production requires manual index creation
- Environment switching requires container recreation (not just restart)

---

## Future Plans

### Planned Features
- [ ] Account closure functionality
- [ ] Transaction history API
- [ ] Admin dashboard
- [ ] More fraud detection rules
- [ ] Distributed tracing (OpenTelemetry)
- [ ] Kubernetes deployment
- [ ] Multi-region support
- [ ] Backup & restore automation

### Performance Optimizations
- [ ] Event caching
- [ ] Batch event processing
- [ ] Read model caching
- [ ] Connection pooling optimization

### Documentation
- [ ] API reference (OpenAPI/Swagger)
- [ ] Video tutorials
- [ ] Architecture decision records (ADRs)
- [ ] Runbooks for operations

---

For more details, see the [documentation](docs/README.md).
