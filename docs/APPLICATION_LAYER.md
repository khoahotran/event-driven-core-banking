# Application Layer - Chi Tiết Code Walkthrough

## 📁 File: `internal/application/account_service.go`

### Tổng Quan
Application Layer là **orchestrator** - điều phối giữa Domain Logic và Infrastructure.

**Nhiệm vụ:**
- Load aggregate từ Event Store
- Execute domain logic
- Save events
- Handle concurrency (retry logic)
- Trigger snapshotting

---

## 1. Struct Definition

```go
type AccountService struct {
    eventStore    *firestore.EventStore      // Để load/save events
    snapshotStore *firestore.SnapshotStore   // Để optimize loading
}

func NewAccountService(
    es *firestore.EventStore,
    ss *firestore.SnapshotStore,
) *AccountService {
    return &AccountService{
        eventStore:    es,
        snapshotStore: ss,
    }
}
```

**Dependency Injection:**
- Không tạo EventStore trong service
- Nhận từ bên ngoài (main.go inject)
- Dễ test (có thể inject mock)

---

## 2. loadAggregate() - State Reconstruction

```go
func (s *AccountService) loadAggregate(
    ctx context.Context,
    id uuid.UUID,
) (*domain.AccountAggregate, error) {
    // Bước 1: Tạo aggregate rỗng
    agg := domain.NewAccountAggregate(id)
    // agg.Balance = 0, agg.Version = 0
    
    // Bước 2: Thử load snapshot (optimization)
    snapshot, err := s.snapshotStore.LoadSnapshot(ctx, id)
    if err == nil && snapshot != nil {
        agg = snapshot  // Bắt đầu từ snapshot thay vì version 0
    }
    
    // Bước 3: Load events SAU snapshot
    events, err := s.eventStore.Load(ctx, id, agg.Version)
    if err != nil {
        return nil, fmt.Errorf("load events failed: %w", err)
    }
    
    // Bước 4: Apply events để rebuild state
    if err := agg.Apply(events); err != nil {
        return nil, fmt.Errorf("apply events failed: %w", err)
    }
    
    return agg, nil
}
```

**Ví dụ với Snapshot:**

```
Không có snapshot:
  Load events 1-100 → Apply all → State at version 100
  
Có snapshot (version 80):
  Load snapshot → State at version 80
  Load events 81-100 → Apply 20 events → State at version 100
  
Tiết kiệm: 80 events không cần load/apply!
```

**Khi nào tạo snapshot?**
```go
// Trong executeCommand():
if event.Sequence % 100 == 0 {
    // Mỗi 100 events, tạo snapshot
    s.snapshotStore.SaveSnapshot(agg)
}
```

---

## 3. executeCommand() - Command Execution Flow

Đây là **core function** của Application Layer. Nó handle:
- Idempotency
- Concurrency
- Snapshotting

```go
func (s *AccountService) executeCommand(
    ctx context.Context,
    aggregateID uuid.UUID,
    commandID string,
    cmd func(*domain.AccountAggregate) (*domain.EventModel, error),
) error {
    // RETRY LOOP cho Optimistic Concurrency Control
    maxRetries := 10
    for i := 0; i < maxRetries; i++ {
        
        // ===== BƯỚC 1: IDEMPOTENCY CHECK =====
        processed, err := s.eventStore.CheckCommandProcessed(ctx, aggregateID, commandID)
        if err != nil {
            return err
        }
        if processed {
            slog.Info("Command already processed", 
                "command_id", commandID, 
                "aggregate_id", aggregateID)
            return nil  // Idempotent: Đã xử lý rồi, return success
        }
        
        // ===== BƯỚC 2: LOAD AGGREGATE =====
        agg, err := s.loadAggregate(ctx, aggregateID)
        if err != nil {
            return err
        }
        
        // ===== BƯỚC 3: EXECUTE DOMAIN LOGIC =====
        event, err := cmd(agg)
        if err != nil {
            // Business error (VD: Insufficient Funds)
            // KHÔNG retry, return ngay
            return err
        }
        
        // ===== BƯỚC 4: SAVE EVENT =====
        if err := s.eventStore.Append(ctx, event); err != nil {
            // Có thể là concurrent modification
            slog.Warn("Append failed, verifying concurrent modification", 
                "retry", i+1, 
                "error", err)
            
            // Linear backoff: 10ms, 20ms, 30ms, ...
            time.Sleep(time.Duration(i+1) * 10 * time.Millisecond)
            continue  // Retry
        }
        
        // ===== BƯỚC 5: SNAPSHOT STRATEGY =====
        if event.Sequence % 100 == 0 {
            // Apply event mới vào aggregate
            agg.Apply([]domain.EventModel{*event})
            
            // Save snapshot trong background (không block)
            go func() {
                if err := s.snapshotStore.SaveSnapshot(context.Background(), agg); err != nil {
                    slog.Error("Failed to save snapshot", 
                        "aggregate_id", agg.ID, 
                        "error", err)
                }
            }()
        }
        
        return nil  // Success!
    }
    
    // Retry hết lần → Fail
    return fmt.Errorf("command failed after %d retries due to concurrent modification", maxRetries)
}
```

### Chi Tiết Từng Bước

#### Bước 1: Idempotency Check

**Vấn đề:**
```
Client gửi request 2 lần (network retry):
  Request 1: POST /accounts {"cmd_id": "cmd-001"}
  Request 2: POST /accounts {"cmd_id": "cmd-001"}  ← Duplicate!
```

**Giải pháp:**
```go
// Lần 1:
CheckCommandProcessed("cmd-001") → false
Execute command
Save event + Mark "cmd-001" as processed

// Lần 2:
CheckCommandProcessed("cmd-001") → true
Return success (không execute lại)
```

**Implementation trong Firestore:**
```go
// Collection: processed_commands
// Document ID: aggregateID_commandID
{
  "aggregate_id": "uuid",
  "created_at": "2026-01-09T..."
}
```

#### Bước 2: Load Aggregate

```go
agg, err := s.loadAggregate(ctx, aggregateID)
```

**Điều gì xảy ra:**
1. Load snapshot (nếu có)
2. Load events sau snapshot
3. Apply events → Rebuild state
4. Return aggregate với state hiện tại

**Ví dụ:**
```go
// Aggregate ID: "account-123"
// Snapshot: version 80, balance = 5000
// Events 81-85:
//   81: MoneyDeposited(1000)
//   82: MoneyWithdrawn(200)
//   83: MoneyDeposited(500)
//   84: MoneyWithdrawn(100)
//   85: MoneyDeposited(300)

agg := loadAggregate("account-123")
// agg.Version = 85
// agg.Balance = 5000 + 1000 - 200 + 500 - 100 + 300 = 6500
```

#### Bước 3: Execute Domain Logic

```go
event, err := cmd(agg)
```

**cmd là gì?**
- Đây là **function parameter** (higher-order function)
- Được truyền vào từ các public methods

**Ví dụ:**
```go
// Public method:
func (s *AccountService) Deposit(ctx context.Context, id uuid.UUID, amount int64, cmdID string) error {
    return s.executeCommand(ctx, id, cmdID, func(agg *domain.AccountAggregate) (*domain.EventModel, error) {
        return agg.Deposit(amount, cmdID)  // ← Đây là cmd
    })
}
```

**Tại sao dùng function parameter?**
- Tránh code duplication
- executeCommand() handle common logic (idempotency, retry, snapshot)
- Mỗi command chỉ cần define domain logic

#### Bước 4: Save Event với Retry

```go
if err := s.eventStore.Append(ctx, event); err != nil {
    // Retry với backoff
    time.Sleep(time.Duration(i+1) * 10 * time.Millisecond)
    continue
}
```

**Khi nào cần retry?**

**Scenario: Concurrent Modification**
```
Time    Thread 1                Thread 2
----    --------                --------
T1      Load(version=5)         
T2                              Load(version=5)
T3      Deposit(100)            
T4      Save(version=6) ✅      
T5                              Withdraw(50)
T6                              Save(version=6) ❌ Conflict!
T7                              Retry: Load(version=6)
T8                              Withdraw(50)
T9                              Save(version=7) ✅
```

**Backoff Strategy:**
```
Retry 1: Sleep 10ms
Retry 2: Sleep 20ms
Retry 3: Sleep 30ms
...
Retry 10: Sleep 100ms
```

**Tại sao linear backoff, không exponential?**
- Concurrent modification thường resolve nhanh
- Không muốn wait quá lâu
- 10 retries × 55ms average = ~550ms max (acceptable)

#### Bước 5: Snapshot Strategy

```go
if event.Sequence % 100 == 0 {
    go func() {
        s.snapshotStore.SaveSnapshot(context.Background(), agg)
    }()
}
```

**Tại sao mỗi 100 events?**
- Trade-off giữa performance và storage
- Quá thường xuyên: Tốn storage
- Quá ít: Load chậm (phải replay nhiều events)

**Tại sao dùng goroutine?**
- Snapshot không critical (chỉ là optimization)
- Không muốn block command execution
- Nếu snapshot fail → Không sao, lần sau load sẽ chậm hơn thôi

---

## 4. Public Methods (Command Handlers)

### 4.1. OpenAccount()

```go
func (s *AccountService) OpenAccount(
    ctx context.Context,
    id uuid.UUID,
    owner string,
    cmdID string,
) error {
    return s.executeCommand(ctx, id, cmdID, func(agg *domain.AccountAggregate) (*domain.EventModel, error) {
        return agg.OpenAccount(owner, cmdID)
    })
}
```

**Flow:**
```
1. executeCommand() được gọi
2. Check idempotency
3. Load aggregate (sẽ rỗng vì account mới)
4. Execute: agg.OpenAccount()
5. Domain check: IsOpen? → false ✅
6. Return event: AccountOpened
7. Save event vào Firestore
8. Return success
```

### 4.2. Deposit() với Metrics

```go
func (s *AccountService) Deposit(
    ctx context.Context,
    id uuid.UUID,
    amount int64,
    cmdID string,
) error {
    err := s.executeCommand(ctx, id, cmdID, func(agg *domain.AccountAggregate) (*domain.EventModel, error) {
        return agg.Deposit(amount, cmdID)
    })
    
    // Chỉ increment metric nếu thành công
    if err == nil {
        monitoring.MoneyInTotal.Add(float64(amount))
    }
    
    return err
}
```

**Prometheus Metric:**
```
# TYPE banking_money_in_total counter
banking_money_in_total 125000
```

**Tại sao track metric ở đây, không phải domain?**
- Domain layer không biết về monitoring
- Application layer là nơi phù hợp cho cross-cutting concerns

### 4.3. StartTransfer() - Saga Initiation

```go
func (s *AccountService) StartTransfer(
    ctx context.Context,
    fromID, toID uuid.UUID,
    amount int64,
    txID uuid.UUID,
    cmdID string,
) error {
    return s.executeCommand(ctx, fromID, cmdID, func(agg *domain.AccountAggregate) (*domain.EventModel, error) {
        return agg.StartTransfer(toID, amount, txID, cmdID)
    })
}
```

**Saga Flow:**
```
1. StartTransfer() tạo event: TransferStarted
2. Event được save vào Firestore
3. SagaWorker nhận event (qua real-time listener)
4. SagaWorker gọi ReceiveTransfer() cho account B
5. Nếu success: TransferDeposited
6. Nếu fail: FailTransfer() + RefundTransfer()
```

---

## 5. Error Handling Strategy

### Business Errors vs Technical Errors

```go
// Business Error (KHÔNG retry)
if a.Balance < amount {
    return ErrInsufficientFunds  // ← User error, không retry
}

// Technical Error (CÓ THỂ retry)
if err := s.eventStore.Append(event); err != nil {
    // ← Network issue, concurrent modification, etc.
    // → Retry
}
```

### Error Propagation

```
Domain Layer:
  return ErrInsufficientFunds
    ↓
Application Layer:
  return err (không wrap)
    ↓
API Layer:
  if errors.Is(err, domain.ErrInsufficientFunds) {
      return HTTP 400
  }
```

---

## 6. Concurrency Patterns

### Optimistic Locking

```go
// Thread 1
agg := Load(version=5)
agg.Deposit(100)
Save(event, expectedVersion=5)  // ✅ Success, version → 6

// Thread 2 (concurrent)
agg := Load(version=5)  // ← Stale read
agg.Withdraw(50)
Save(event, expectedVersion=5)  // ❌ Fail, version is now 6
// → Retry: Load(version=6), Withdraw(50), Save(expectedVersion=6)
```

### Retry with Backoff

```go
for i := 0; i < maxRetries; i++ {
    err := s.eventStore.Append(event)
    if err == nil {
        return nil  // Success
    }
    
    // Exponential backoff would be:
    // time.Sleep(time.Duration(1 << i) * 10 * time.Millisecond)
    // → 10ms, 20ms, 40ms, 80ms, 160ms, ...
    
    // Linear backoff (chosen):
    time.Sleep(time.Duration(i+1) * 10 * time.Millisecond)
    // → 10ms, 20ms, 30ms, 40ms, 50ms, ...
}
```

---

## 7. Testing Strategy

### Unit Test Example

```go
func TestAccountService_Deposit(t *testing.T) {
    // Arrange
    mockEventStore := &MockEventStore{}
    mockSnapshotStore := &MockSnapshotStore{}
    service := NewAccountService(mockEventStore, mockSnapshotStore)
    
    // Mock: Account đã open, balance = 1000
    mockEventStore.LoadFunc = func(ctx, id, version) ([]EventModel, error) {
        return []EventModel{
            {Type: EventAccountOpened, Sequence: 1},
            {Type: EventMoneyDeposited, Payload: {Amount: 1000}, Sequence: 2},
        }, nil
    }
    
    // Act
    err := service.Deposit(context.Background(), uuid.New(), 500, "cmd-001")
    
    // Assert
    assert.NoError(t, err)
    assert.Equal(t, 1, mockEventStore.AppendCallCount)
    
    savedEvent := mockEventStore.LastAppendedEvent
    assert.Equal(t, EventMoneyDeposited, savedEvent.Type)
    assert.Equal(t, int64(500), savedEvent.Payload.Amount)
}
```

---

## Tổng Kết Application Layer

### Trách Nhiệm

1. **Orchestration**: Điều phối domain logic và infrastructure
2. **Transaction Management**: Handle idempotency, concurrency
3. **Performance Optimization**: Snapshotting, caching
4. **Cross-Cutting Concerns**: Logging, metrics, tracing

### Design Patterns Sử Dụng

1. **Command Pattern**: executeCommand() là command executor
2. **Template Method**: executeCommand() là template, cmd là variation
3. **Retry Pattern**: Với linear backoff
4. **Repository Pattern**: EventStore, SnapshotStore

### Best Practices

1. ✅ **Thin Application Layer**: Logic nằm ở domain, không ở đây
2. ✅ **Idempotency**: Mọi command đều idempotent
3. ✅ **Retry Logic**: Handle transient failures
4. ✅ **Async Optimization**: Snapshot trong background
