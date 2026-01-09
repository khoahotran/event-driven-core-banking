# Event-Driven Core Banking System - Tổng Quan Kiến Trúc

## 📚 Mục Lục
1. [Giới Thiệu Tổng Quan](#giới-thiệu-tổng-quan)
2. [Kiến Trúc Hệ Thống](#kiến-trúc-hệ-thống)
3. [Các Pattern Chính](#các-pattern-chính)
4. [Luồng Dữ Liệu](#luồng-dữ-liệu)
5. [Chi Tiết Từng Layer](#chi-tiết-từng-layer)

---

## Giới Thiệu Tổng Quan

### Hệ thống này là gì?
Đây là một **Core Banking System** (hệ thống ngân hàng lõi) được xây dựng theo kiến trúc **Event-Driven** (hướng sự kiện), sử dụng các pattern tiên tiến:
- **Event Sourcing**: Lưu trữ toàn bộ lịch sử thay đổi dưới dạng events
- **CQRS**: Tách biệt Command (ghi) và Query (đọc)
- **Saga Pattern**: Xử lý distributed transactions
- **Real-time Fraud Detection**: Phát hiện gian lận theo thời gian thực

### Tại sao xây dựng như vậy?

#### 1. **Event Sourcing** thay vì CRUD truyền thống
**CRUD truyền thống:**
```
Account { id: 1, balance: 1000 }
→ UPDATE balance = 900
→ Mất hết lịch sử, không biết tại sao balance = 900
```

**Event Sourcing:**
```
Event 1: AccountOpened(owner="Alice")
Event 2: MoneyDeposited(amount=1000)
Event 3: MoneyWithdrawn(amount=100)
→ Replay events → balance = 900
→ Có đầy đủ lịch sử, audit trail, có thể time-travel
```

#### 2. **CQRS** - Tối ưu hóa Read và Write
```
Write Side (Commands):
  POST /accounts → EventStore (Firestore)
  ↓
  Append Event → Optimistic Concurrency Control
  
Read Side (Queries):
  GET /accounts/:id → ProjectionRepo (Firestore)
  ↓
  O(1) lookup, không cần replay events
```

#### 3. **Saga Pattern** - Distributed Transactions
```
Transfer A → B:
  1. Debit A (TransferStarted)
  2. Credit B (TransferDeposited)
  3. If fail → Refund A (TransferRefunded)
  
Không dùng 2PC (Two-Phase Commit) → eventual consistency
```

---

## Kiến Trúc Hệ Thống

### High-Level Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                        CLIENT LAYER                         │
│  (Postman, Web App, Mobile App)                             │
└───────────────────────────┬─────────────────────────────────┘
                            │ HTTP/GraphQL
                            ↓
┌─────────────────────────────────────────────────────────────┐
│                      API LAYER (Server)                     │
│  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐       │
│  │  REST API    │  │   GraphQL    │  │  Prometheus  │       │
│  │   (Gin)      │  │   (gqlgen)   │  │   Metrics    │       │
│  └──────┬───────┘  └──────┬───────┘  └──────────────┘       │
└─────────┼─────────────────┼─────────────────────────────────┘
          │                 │
          ↓                 ↓
┌─────────────────────────────────────────────────────────────┐
│                   APPLICATION LAYER                         │
│  ┌────────────────┐  ┌────────────────┐                     │
│  │ AccountService │  │  SagaManager   │                     │
│  │ (Commands)     │  │ (Orchestration)│                     │
│  └────────┬───────┘  └───────┬────────┘                     │
└───────────┼──────────────────┼──────────────────────────────┘
            │                  │
            ↓                  ↓
┌─────────────────────────────────────────────────────────────┐
│                     DOMAIN LAYER                            │
│  ┌──────────────────────────────────────────────────┐       │
│  │    AccountAggregate (Pure Business Logic)        │       │
│  │  - OpenAccount()   - Deposit()   - Withdraw()    │       │
│  │  - StartTransfer() - FreezeAccount()             │       │
│  └──────────────────────────────────────────────────┘       │
└─────────────────────────────────────────────────────────────┘
                                │
                                ↓ Events
┌─────────────────────────────────────────────────────────────┐
│                 INFRASTRUCTURE LAYER                        │
│  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐       │
│  │  EventStore  │  │SnapshotStore │  │ProjectionRepo│       │
│  │ (Firestore)  │  │ (Firestore)  │  │ (Firestore)  │       │
│  └──────────────┘  └──────────────┘  └──────────────┘       │
└─────────────────────────────────────────────────────────────┘
                                │
                                ↓
┌─────────────────────────────────────────────────────────────┐
│                    WORKERS (Background)                     │
│  ┌────────────────┐  ┌────────────────┐  ┌──────────────┐   │
│  │ProjectionWorker│  │   SagaWorker   │  │  FraudWorker │   │
│  │  (Read Model)  │  │   (Transfers)  │  │  (Detection) │   │
│  └────────────────┘  └────────────────┘  └──────────────┘   │
└─────────────────────────────────────────────────────────────┘
```

---

## Các Pattern Chính

### 1. Event Sourcing Pattern

**Khái niệm:**
- Thay vì lưu state hiện tại, lưu toàn bộ events
- State = replay tất cả events từ đầu

**Ví dụ trong code:**
```go
// Domain: Tạo event
func (a *AccountAggregate) Deposit(amount int64) (*EventModel, error) {
    if !a.IsOpen {
        return nil, ErrAccountNotOpen
    }
    
    // Tạo event, KHÔNG thay đổi state ngay
    payload := MoneyMoved{Amount: amount}
    return a.createEvent(EventMoneyDeposited, payload, metadata)
}

// Infrastructure: Lưu event
func (es *EventStore) Append(event *EventModel) error {
    // Lưu vào Firestore collection "events"
    // Optimistic Concurrency Control: check version
}

// Domain: Apply event để rebuild state
func (a *AccountAggregate) Apply(events []EventModel) error {
    for _, e := range events {
        switch e.Type {
        case EventMoneyDeposited:
            var p MoneyMoved
            json.Unmarshal(e.Payload, &p)
            a.Balance += p.Amount  // Rebuild state
        }
    }
}
```

### 2. CQRS Pattern

**Khái niệm:**
- **Command Side**: Xử lý writes (POST, PUT, DELETE)
- **Query Side**: Xử lý reads (GET)
- Hai side hoàn toàn độc lập

**Trong hệ thống này:**

**Write Side (Command):**
```
POST /accounts
  ↓
AccountService.OpenAccount()
  ↓
AccountAggregate.OpenAccount() → Event
  ↓
EventStore.Append(event)
  ↓
Firestore "events" collection
```

**Read Side (Query):**
```
GET /accounts/:id
  ↓
ProjectionRepo.GetAccount(id)
  ↓
Firestore "accounts" collection (O(1) lookup)
```

**Synchronization (Workers):**
```
ProjectionWorker:
  Listen to new events
  ↓
  Apply to "accounts" collection
  ↓
  Keep read model up-to-date
```

### 3. Saga Pattern (Orchestration)

**Khái niệm:**
- Xử lý distributed transactions
- Không dùng 2PC (blocking)
- Dùng compensating transactions

**Ví dụ Transfer A → B:**

```
Happy Path:
  1. TransferStarted (Debit A)
  2. TransferDeposited (Credit B)
  3. Done ✅

Failure Path:
  1. TransferStarted (Debit A)
  2. Credit B fails ❌
  3. TransferRefunded (Refund A) ← Compensation
```

**Code:**
```go
func (sm *SagaManager) handleTransferStarted(event EventModel) {
    // Step 1: Debit đã xong (event này)
    
    // Step 2: Credit B
    err := sm.accountSvc.ReceiveTransfer(...)
    if err != nil {
        // Step 3: Compensation - Refund A
        sm.accountSvc.RefundTransfer(...)
    }
}
```

### 4. Optimistic Concurrency Control (OCC)

**Khái niệm:**
- Không lock database
- Mỗi aggregate có version
- Khi save, check version có thay đổi không

**Code:**
```go
func (es *EventStore) Append(event *EventModel) error {
    return tx.RunTransaction(func(tx *Transaction) error {
        // 1. Đọc version hiện tại
        currentVersion := getVersion(event.AggregateID)
        
        // 2. Check concurrent modification
        if event.Sequence != currentVersion + 1 {
            return ErrConcurrentModification
        }
        
        // 3. Save event + update version
        saveEvent(event)
        updateVersion(event.AggregateID, event.Sequence)
    })
}
```

**Retry logic trong AccountService:**
```go
func (s *AccountService) executeCommand(...) error {
    maxRetries := 10
    for i := 0; i < maxRetries; i++ {
        err := s.eventStore.Append(event)
        if err == nil {
            return nil  // Success
        }
        
        // Concurrent modification → Retry
        time.Sleep(time.Duration(i+1) * 10 * time.Millisecond)
    }
    return ErrMaxRetriesExceeded
}
```

---

## Luồng Dữ Liệu

### Luồng 1: Tạo Account

```
1. Client Request:
   POST /accounts
   Body: {"owner": "Alice", "cmd_id": "cmd-001"}

2. API Handler (handlers.go):
   router.createAccount()
   ↓
   Generate UUID
   ↓
   Call AccountService.OpenAccount()

3. Application Service (account_service.go):
   executeCommand()
   ↓
   Check idempotency (cmd_id đã xử lý chưa?)
   ↓
   Load aggregate (từ events + snapshot)
   ↓
   Execute domain logic

4. Domain Logic (account-aggregate.go):
   AccountAggregate.OpenAccount()
   ↓
   Validate: account chưa open
   ↓
   Create event: AccountOpened

5. Save Event (event_store.go):
   EventStore.Append()
   ↓
   Firestore Transaction:
     - Check version (OCC)
     - Save to "events" collection
     - Update "aggregates" version
     - Mark "processed_commands"

6. Worker Processing (projection_worker.go):
   Listen to new events
   ↓
   Receive: AccountOpened event
   ↓
   ProjectionRepo.UpsertAccount()
   ↓
   Save to "accounts" collection (Read Model)

7. Response:
   201 Created
   {"id": "uuid-here"}
```

### Luồng 2: Transfer A → B

```
1. Client Request:
   POST /transfers
   Body: {"from": "A", "to": "B", "amount": 100}

2. API Handler:
   router.transfer()
   ↓
   Generate transaction ID
   ↓
   AccountService.StartTransfer()

3. Debit A:
   AccountAggregate(A).StartTransfer()
   ↓
   Validate: balance >= 100
   ↓
   Create event: TransferStarted
   ↓
   EventStore.Append()
   ↓
   A.Balance -= 100 (in event stream)

4. Saga Worker Picks Up:
   SagaManager.handleTransferStarted()
   ↓
   Extract: from=A, to=B, amount=100
   ↓
   Try credit B

5. Credit B:
   AccountService.ReceiveTransfer(B)
   ↓
   AccountAggregate(B).ReceiveTransfer()
   ↓
   Create event: TransferDeposited
   ↓
   B.Balance += 100

6. Success Path:
   Both events saved
   ↓
   ProjectionWorker updates both accounts
   ↓
   Read model shows: A=900, B=100

7. Failure Path (if B fails):
   SagaManager detects error
   ↓
   AccountService.RefundTransfer(A)
   ↓
   Create event: TransferRefunded
   ↓
   A.Balance += 100 (compensation)
```

### Luồng 3: Fraud Detection

```
1. Transaction occurs:
   MoneyWithdrawn or TransferStarted event

2. FraudWorker picks up:
   analyzeEvent()
   ↓
   Track timestamp in VelocityTracker
   ↓
   Check: > 3 transactions in 10 seconds?

3. If fraud detected:
   Generate freeze command
   ↓
   AccountService.FreezeAccount()
   ↓
   Create event: AccountFrozen
   ↓
   Increment Prometheus metric

4. Subsequent transactions:
   AccountAggregate.Deposit()
   ↓
   Check: if (a.IsFrozen) return ErrAccountFrozen
   ↓
   Reject transaction
```

---

## Chi Tiết Từng Layer

### Layer 1: Domain Layer (Pure Business Logic)

**Vị trí:** `internal/domain/`

**Nguyên tắc:**
- Không phụ thuộc vào infrastructure (database, API, etc.)
- Chứa business rules thuần túy
- Immutable events

**Files:**
- `account-aggregate.go`: Core business logic
- `events.go`: Event definitions
- `errors.go`: Domain errors

**Sẽ phân tích chi tiết trong document riêng**

### Layer 2: Application Layer (Use Cases)

**Vị trí:** `internal/application/`

**Nhiệm vụ:**
- Orchestrate domain logic
- Handle transactions
- Coordinate workers

**Files:**
- `account_service.go`: Command handlers
- `saga_manager.go`: Transfer orchestration
- `projection_worker.go`: Read model sync
- `fraud_worker.go`: Fraud detection

### Layer 3: Infrastructure Layer (Technical Details)

**Vị trí:** `internal/infrastructure/`

**Nhiệm vụ:**
- Implement persistence
- External integrations
- Monitoring

**Packages:**
- `firestore/`: Firestore implementations
- `monitoring/`: Prometheus metrics

### Layer 4: API Layer (Interface)

**Vị trí:** `internal/api/`

**Nhiệm vụ:**
- HTTP endpoints
- GraphQL resolvers
- Request validation

**Files:**
- `handlers.go`: REST API
- `graphql/`: GraphQL schema & resolvers

---

## Firestore Collections Schema

### Collection: `events`
```javascript
{
  "id": 1,                    // Global sequence
  "aggregate_id": "uuid",     // Account ID
  "sequence": 1,              // Per-aggregate sequence
  "event_type": "AccountOpened",
  "payload": {...},           // Event data
  "metadata": {
    "command_id": "cmd-001"
  },
  "created_at": "2026-01-09T..."
}
```

### Collection: `aggregates`
```javascript
{
  "version": 5  // Current version (for OCC)
}
```

### Collection: `accounts` (Read Model)
```javascript
{
  "account_id": "uuid",
  "owner": "Alice",
  "balance": 1000,
  "is_frozen": false,
  "last_sequence": 5,  // Idempotency
  "updated_at": "..."
}
```

### Collection: `processed_commands`
```javascript
{
  "aggregate_id": "uuid",
  "created_at": "..."
}
```

### Collection: `checkpoints`
```javascript
{
  "last_event_id": 42  // Worker progress
}
```

