# 📚 Event-Driven Core Banking - Documentation Index

## Chào Mừng!

Đây là bộ documentation đầy đủ cho hệ thống Core Banking được xây dựng theo kiến trúc Event-Driven với Event Sourcing và CQRS patterns.

---

## 📖 Cách Đọc Documentation

### Nếu bạn là người mới:
1. Đọc **ARCHITECTURE_OVERVIEW.md** trước để hiểu big picture
2. Đọc **DOMAIN_LAYER.md** để hiểu business logic
3. Đọc **APPLICATION_LAYER.md** để hiểu cách orchestrate
4. Đọc các phần còn lại theo thứ tự

### Nếu bạn đã biết Event Sourcing:
- Nhảy thẳng vào phần bạn quan tâm
- Mỗi document độc lập, có thể đọc riêng

### Nếu bạn muốn implement tính năng mới:
1. Đọc **DOMAIN_LAYER.md** - Thêm business logic
2. Đọc **APPLICATION_LAYER.md** - Thêm command handler
3. Đọc **API_LAYER.md** - Expose API endpoint

---

## 📑 Danh Sách Documents

### 1. Tổng Quan Kiến Trúc
**File:** `ARCHITECTURE_OVERVIEW.md`

**Nội dung:**
- High-level architecture diagram
- Các pattern chính (Event Sourcing, CQRS, Saga)
- Luồng dữ liệu end-to-end
- Firestore schema design
- Giải thích tại sao thiết kế như vậy

**Đọc khi:**
- Bạn mới join project
- Muốn hiểu tổng quan hệ thống
- Cần present cho stakeholders

---

### 2. Domain Layer - Business Logic
**File:** `DOMAIN_LAYER.md`

**Nội dung:**
- Chi tiết từng dòng code trong `account-aggregate.go`
- Giải thích mỗi business rule
- Tại sao dùng int64 cho balance
- Tại sao không update state ngay
- Apply() function - State reconstruction
- Testing strategies

**Đọc khi:**
- Cần thêm business rule mới
- Debug business logic
- Hiểu Event Sourcing pattern

**Code được phân tích:**
```
internal/domain/
├── account-aggregate.go  ✅ Chi tiết từng dòng
├── events.go            ✅ Event definitions
└── errors.go            ✅ Domain errors
```

---

### 3. Application Layer - Orchestration
**File:** `APPLICATION_LAYER.md`

**Nội dung:**
- AccountService chi tiết
- executeCommand() - Core function
- Idempotency implementation
- Retry logic với backoff
- Snapshot strategy
- Error handling patterns

**Đọc khi:**
- Cần thêm command mới
- Optimize performance
- Handle concurrency issues

**Code được phân tích:**
```
internal/application/
├── account_service.go     ✅ Command handlers
├── saga_manager.go        📝 Sẽ phân tích
├── projection_worker.go   📝 Sẽ phân tích
└── fraud_worker.go        📝 Sẽ phân tích
```

---

### 4. Infrastructure Layer - Firestore
**File:** `INFRASTRUCTURE_LAYER.md` (Đang tạo)

**Nội dung sẽ có:**
- EventStore implementation
- Firestore transactions
- Optimistic Concurrency Control
- Real-time listeners
- Indexing strategy
- SnapshotStore implementation
- ProjectionRepository

**Đọc khi:**
- Cần optimize database queries
- Debug transaction issues
- Migrate sang database khác

**Code sẽ phân tích:**
```
internal/infrastructure/firestore/
├── client.go              📝 Connection management
├── event_store.go         📝 Event persistence
├── snapshot_store.go      📝 Snapshot optimization
├── projection_repo.go     📝 Read model
└── checkpoint_store.go    📝 Worker progress
```

---

### 5. API Layer - REST & GraphQL
**File:** `API_LAYER.md` (Đang tạo)

**Nội dung sẽ có:**
- REST endpoints với Gin
- GraphQL schema & resolvers
- Request validation
- Error mapping (domain errors → HTTP codes)
- Middleware (logging, metrics)

**Đọc khi:**
- Thêm API endpoint mới
- Debug API issues
- Implement authentication

**Code sẽ phân tích:**
```
internal/api/
├── handlers.go            📝 REST API
├── router.go              📝 Route setup
└── graphql/
    ├── schema.graphql     📝 GraphQL schema
    └── resolver.go        📝 Resolvers
```

---

### 6. Workers - Background Processing
**File:** `WORKERS.md` (Đang tạo)

**Nội dung sẽ có:**
- ProjectionWorker - Read model sync
- SagaManager - Distributed transactions
- FraudWorker - Real-time detection
- Checkpoint mechanism
- Real-time event listeners

**Đọc khi:**
- Debug worker issues
- Optimize worker performance
- Add new background job

**Code sẽ phân tích:**
```
internal/application/
├── projection_worker.go   📝 Read model updates
├── saga_manager.go        📝 Transfer orchestration
└── fraud_worker.go        📝 Fraud detection
```

---

### 7. Fraud Detection Engine
**File:** `FRAUD_DETECTION.md` (Đang tạo)

**Nội dung sẽ có:**
- Velocity rule implementation
- Silence + Burst detection
- In-memory tracking
- Automatic account freezing
- Metrics integration

**Đọc khi:**
- Thêm fraud rule mới
- Tune detection thresholds
- Debug false positives

---

### 8. Monitoring & Observability
**File:** `MONITORING.md` (Đang tạo)

**Nội dung sẽ có:**
- Prometheus metrics
- Structured logging
- Tracing (request IDs)
- Alerting strategies
- Dashboard examples

**Đọc khi:**
- Setup monitoring
- Debug production issues
- Create dashboards

---

### 9. Deployment & Operations
**File:** `DEPLOYMENT.md` (Đang tạo)

**Nội dung sẽ có:**
- Docker setup
- Environment switching
- Firestore emulator vs production
- Backup & restore
- Scaling strategies

**Đọc khi:**
- Deploy lần đầu
- Switch environments
- Production issues

---

### 10. Testing Guide
**File:** `TESTING.md` (Đang tạo)

**Nội dung sẽ có:**
- Unit testing strategies
- Integration testing
- Load testing scripts
- Fraud detection tests
- Test data setup

**Đọc khi:**
- Viết tests
- CI/CD setup
- Verify system integrity

---

## 🎯 Quick Reference

### Tôi muốn...

#### ...hiểu hệ thống hoạt động như thế nào
→ Đọc `ARCHITECTURE_OVERVIEW.md`

#### ...thêm business rule mới
→ Đọc `DOMAIN_LAYER.md` → Sửa `account-aggregate.go`

#### ...thêm API endpoint
→ Đọc `API_LAYER.md` → Sửa `handlers.go`

#### ...optimize performance
→ Đọc `APPLICATION_LAYER.md` (snapshot) + `INFRASTRUCTURE_LAYER.md` (indexing)

#### ...debug concurrent modification error
→ Đọc `APPLICATION_LAYER.md` (retry logic) + `INFRASTRUCTURE_LAYER.md` (OCC)

#### ...thêm fraud rule
→ Đọc `FRAUD_DETECTION.md` → Sửa `fraud_worker.go`

#### ...deploy production
→ Đọc `DEPLOYMENT.md` + `PRODUCTION_SETUP.md`

---

## 📊 Code Coverage

### Documents đã hoàn thành: ✅

| Layer | File | Status | Document |
|-------|------|--------|----------|
| Domain | account-aggregate.go | ✅ | DOMAIN_LAYER.md |
| Domain | events.go | ✅ | DOMAIN_LAYER.md |
| Application | account_service.go | ✅ | APPLICATION_LAYER.md |

### Documents đang tạo: 📝

| Layer | Files | Document |
|-------|-------|----------|
| Infrastructure | firestore/*.go | INFRASTRUCTURE_LAYER.md |
| API | handlers.go, graphql/* | API_LAYER.md |
| Workers | *_worker.go | WORKERS.md |
| Monitoring | monitoring/* | MONITORING.md |

---

## 🔗 Related Documents

### Setup & Configuration
- `README.md` - Quick start guide
- `ENVIRONMENT_GUIDE.md` - Environment switching
- `PRODUCTION_SETUP.md` - Production deployment
- `PRODUCTION_STATUS.md` - Current status

### Architecture Decisions
- `ARCHITECTURE_OVERVIEW.md` - Why Event Sourcing?
- `DOMAIN_LAYER.md` - Why pure functions?
- `APPLICATION_LAYER.md` - Why retry logic?

---

## 💡 Tips

### Khi đọc code:
1. Bắt đầu từ `main.go` để thấy dependency injection
2. Theo dõi một request từ API → Service → Domain → Infrastructure
3. Đọc tests để hiểu expected behavior

### Khi debug:
1. Check logs: `docker-compose logs -f server`
2. Check metrics: `http://localhost:9090`
3. Check Firestore UI: `http://localhost:4000/firestore`

### Khi thêm feature:
1. Domain first: Thêm business logic
2. Application: Thêm command handler
3. API: Expose endpoint
4. Test: Viết tests
5. Document: Update docs

---

## 🤝 Contributing

Khi thêm code mới:
1. Follow existing patterns
2. Add inline comments cho logic phức tạp
3. Update relevant documentation
4. Add tests

---

## 📞 Support

Nếu có câu hỏi:
1. Đọc document tương ứng
2. Check code examples
3. Run tests để verify understanding

---

**Happy Coding! 🚀**
