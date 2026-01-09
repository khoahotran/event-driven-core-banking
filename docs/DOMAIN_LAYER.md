# Domain Layer - Chi Tiết Code Walkthrough

## 📁 File: `internal/domain/account-aggregate.go`

### Tổng Quan
File này chứa **pure business logic** của Account. Không có dependency vào database, API, hay bất kỳ infrastructure nào.

---

## 1. Package và Imports

```go
package domain

import (
    "encoding/json"  // Để serialize event payload
    "errors"         // Tạo domain errors
    "time"          // Timestamp cho events
    
    "github.com/google/uuid"  // UUID cho aggregate ID
)
```

**Tại sao không import database?**
- Domain layer phải **technology-agnostic**
- Có thể test mà không cần database
- Có thể swap infrastructure (Firestore → PostgreSQL) mà không đổi domain logic

---

## 2. Domain Errors

```go
var (
    ErrAccountAlreadyOpen = errors.New("account already open")
    ErrAccountNotOpen     = errors.New("account not open")
    ErrInsufficientFunds  = errors.New("insufficient funds")
    ErrInvalidAmount      = errors.New("invalid amount")
    ErrAccountFrozen      = errors.New("account is frozen")
)
```

**Tại sao define errors ở đây?**
- Đây là **business rules**, không phải technical errors
- Application layer có thể handle khác nhau:
  - `ErrInsufficientFunds` → HTTP 400 (Bad Request)
  - `ErrAccountFrozen` → HTTP 403 (Forbidden)
  - Database error → HTTP 500 (Internal Server Error)

---

## 3. AccountAggregate Struct

```go
type AccountAggregate struct {
    ID       uuid.UUID  // Unique identifier
    Balance  int64      // Current balance (in cents, không dùng float!)
    Version  uint64     // For Optimistic Concurrency Control
    IsOpen   bool       // Account state
    IsFrozen bool       // Fraud detection flag
}
```

### Tại sao Balance là int64, không phải float64?

**❌ KHÔNG dùng float:**
```go
var balance float64 = 0.1 + 0.2
// balance = 0.30000000000000004 (floating point error!)
```

**✅ Dùng int64 (cents):**
```go
var balance int64 = 10 + 20  // 30 cents = $0.30
```

### Version là gì?

**Optimistic Concurrency Control (OCC):**
```
Thread 1:                    Thread 2:
Load(version=5)              Load(version=5)
Balance = 1000               Balance = 1000
Deposit(100)                 Withdraw(50)
Save(version=6) ✅           Save(version=6) ❌ Conflict!
```

Firestore sẽ reject Thread 2 vì version đã là 6, không còn là 5.

---

## 4. Constructor

```go
func NewAccountAggregate(id uuid.UUID) *AccountAggregate {
    return &AccountAggregate{
        ID:      id,
        Balance: 0,      // Bắt đầu với 0
        Version: 0,      // Chưa có event nào
        IsOpen:  false,  // Phải gọi OpenAccount() trước
    }
}
```

**Tại sao không cho phép set Balance ngay?**
- Trong Event Sourcing, state chỉ thay đổi qua events
- Muốn có balance → phải có event `MoneyDeposited`

---

## 5. createEvent() - Event Factory

```go
func (a *AccountAggregate) createEvent(
    eventType EventType,           // Loại event (AccountOpened, MoneyDeposited, etc.)
    payload interface{},           // Data của event
    meta map[string]interface{},  // Metadata (command_id, user_id, etc.)
) (*EventModel, error) {
    // Serialize payload thành JSON
    payloadBytes, err := json.Marshal(payload)
    if err != nil {
        return nil, err
    }
    
    // Serialize metadata
    metaBytes, err := json.Marshal(meta)
    if err != nil {
        return nil, err
    }
    
    // Tạo event với sequence = version + 1
    return &EventModel{
        AggregateID: a.ID,
        Sequence:    a.Version + 1,  // ← Quan trọng cho OCC
        Type:        eventType,
        Payload:     payloadBytes,
        Metadata:    metaBytes,
        CreatedAt:   time.Now(),
    }, nil
}
```

**Tại sao Sequence = Version + 1?**

```
Current State: Version = 5
New Event: Sequence = 6

Khi save:
  - Firestore check: current version == 5? ✅
  - Save event với sequence = 6
  - Update aggregate version = 6
```

---

## 6. Command Handlers (Business Logic)

### 6.1. OpenAccount()

```go
func (a *AccountAggregate) OpenAccount(owner string, commandID string) (*EventModel, error) {
    // BUSINESS RULE: Không thể open account đã open
    if a.IsOpen {
        return nil, ErrAccountAlreadyOpen
    }
    
    // Tạo event (KHÔNG thay đổi state ngay!)
    payload := AccountOpened{Owner: owner}
    return a.createEvent(EventAccountOpened, payload, map[string]interface{}{
        "command_id": commandID,  // Để check idempotency
    })
}
```

**Luồng hoạt động:**
```
1. Client: POST /accounts {"owner": "Alice"}
2. AccountService gọi: OpenAccount("Alice", "cmd-001")
3. Domain check: IsOpen? → false ✅
4. Return event (chưa save!)
5. AccountService save event vào EventStore
6. EventStore save vào Firestore
7. Worker nhận event → Apply → Update read model
```

**Tại sao không update state ngay?**
- Trong Event Sourcing: **Events are the source of truth**
- State chỉ là derived data (tính toán từ events)
- Nếu save event fail → state không thay đổi (consistency)

### 6.2. Deposit()

```go
func (a *AccountAggregate) Deposit(amount int64, commandID string) (*EventModel, error) {
    // BUSINESS RULE 1: Account phải open
    if !a.IsOpen {
        return nil, ErrAccountNotOpen
    }
    
    // BUSINESS RULE 2: Account không bị frozen
    if a.IsFrozen {
        return nil, ErrAccountFrozen
    }
    
    // BUSINESS RULE 3: Amount phải > 0
    if amount <= 0 {
        return nil, ErrInvalidAmount
    }
    
    // Tất cả rules pass → Tạo event
    payload := MoneyMoved{Amount: amount}
    return a.createEvent(EventMoneyDeposited, payload, map[string]interface{}{
        "command_id": commandID,
    })
}
```

**Ví dụ thực tế:**
```go
// Scenario 1: Success
agg := LoadAggregate("account-123")
// agg.IsOpen = true, agg.IsFrozen = false
event, err := agg.Deposit(1000, "cmd-001")
// err = nil, event = MoneyDeposited{Amount: 1000}

// Scenario 2: Account frozen
agg.IsFrozen = true
event, err := agg.Deposit(1000, "cmd-002")
// err = ErrAccountFrozen, event = nil

// Scenario 3: Invalid amount
event, err := agg.Deposit(-100, "cmd-003")
// err = ErrInvalidAmount, event = nil
```

### 6.3. Withdraw()

```go
func (a *AccountAggregate) Withdraw(amount int64, commandID string) (*EventModel, error) {
    // Same checks như Deposit
    if !a.IsOpen {
        return nil, ErrAccountNotOpen
    }
    if a.IsFrozen {
        return nil, ErrAccountFrozen
    }
    if amount <= 0 {
        return nil, ErrInvalidAmount
    }
    
    // BUSINESS RULE 4: Phải có đủ tiền
    if a.Balance < amount {
        return nil, ErrInsufficientFunds
    }
    
    payload := MoneyMoved{Amount: amount}
    return a.createEvent(EventMoneyWithdrawn, payload, map[string]interface{}{
        "command_id": commandID,
    })
}
```

**Tại sao check Balance ở đây?**
- Balance là **current state** (đã được rebuild từ events)
- Đây là business rule: "Không thể rút quá số dư"

**Ví dụ:**
```go
// Event history:
// 1. AccountOpened
// 2. MoneyDeposited(1000)
// 3. MoneyWithdrawn(200)
// → Balance = 800 (after replay)

agg.Withdraw(900, "cmd-004")
// → ErrInsufficientFunds (vì 800 < 900)

agg.Withdraw(500, "cmd-005")
// → Event: MoneyWithdrawn(500) ✅
```

### 6.4. StartTransfer() - Saga Pattern

```go
func (a *AccountAggregate) StartTransfer(
    toAccount uuid.UUID,  // Người nhận
    amount int64,
    txID uuid.UUID,       // Transaction ID (để track saga)
    commandID string,
) (*EventModel, error) {
    // Same validation
    if !a.IsOpen {
        return nil, ErrAccountNotOpen
    }
    if a.IsFrozen {
        return nil, ErrAccountFrozen
    }
    if amount <= 0 {
        return nil, ErrInvalidAmount
    }
    if a.Balance < amount {
        return nil, ErrInsufficientFunds
    }
    
    // Tạo event với full transfer info
    payload := TransferEvent{
        TransactionID: txID,
        FromAccount:   a.ID,
        ToAccount:     toAccount,
        Amount:        amount,
    }
    return a.createEvent(EventTransferStarted, payload, map[string]interface{}{
        "command_id": commandID,
    })
}
```

**Saga Flow:**
```
Step 1: StartTransfer(A → B, $100)
  → Event: TransferStarted
  → A.Balance -= 100 (khi apply event)

Step 2: SagaManager nhận event
  → Gọi ReceiveTransfer(B, $100)

Step 3a: Success
  → Event: TransferDeposited
  → B.Balance += 100

Step 3b: Failure (B không tồn tại)
  → Event: TransferFailed
  → Gọi RefundTransfer(A, $100)
  → Event: TransferRefunded
  → A.Balance += 100 (compensation)
```

### 6.5. ReceiveTransfer()

```go
func (a *AccountAggregate) ReceiveTransfer(
    amount int64,
    txID uuid.UUID,
    fromAccount uuid.UUID,
    commandID string,
) (*EventModel, error) {
    // BUSINESS DECISION: Có nhận tiền vào account đã đóng không?
    // Ở đây: KHÔNG
    if !a.IsOpen {
        return nil, ErrAccountNotOpen
    }
    
    payload := TransferEvent{
        TransactionID: txID,
        FromAccount:   fromAccount,
        ToAccount:     a.ID,
        Amount:        amount,
    }
    return a.createEvent(EventTransferDeposited, payload, map[string]interface{}{
        "command_id": commandID,
    })
}
```

**Tại sao không check IsFrozen?**
- Business decision: Account bị frozen chỉ **không cho rút tiền**, vẫn nhận được tiền
- Có thể thay đổi tùy business requirements

### 6.6. RefundTransfer() - Compensation

```go
func (a *AccountAggregate) RefundTransfer(
    amount int64,
    txID uuid.UUID,
    commandID string,
) (*EventModel, error) {
    // Compensation có thể xảy ra ngay cả khi account closed?
    // Ở đây: YÊU CẦU account phải open
    if !a.IsOpen {
        return nil, ErrAccountNotOpen
    }
    
    payload := TransferRefunded{
        TransactionID: txID,
        Amount:        amount,
    }
    return a.createEvent(EventTransferRefunded, payload, map[string]interface{}{
        "command_id": commandID,
    })
}
```

### 6.7. FreezeAccount() - Fraud Detection

```go
func (a *AccountAggregate) FreezeAccount(reason string, commandID string) (*EventModel, error) {
    // Idempotent: Nếu đã frozen, return nil (không phải error)
    if a.IsFrozen {
        return nil, nil
    }
    
    payload := AccountFrozenPayload{Reason: reason}
    return a.createEvent(EventAccountFrozen, payload, map[string]interface{}{
        "command_id": commandID,
    })
}
```

**Tại sao return nil, nil thay vì error?**
- Idempotency: Freeze 2 lần = freeze 1 lần
- Không phải lỗi, chỉ là no-op

---

## 7. Apply() - State Reconstruction

```go
func (a *AccountAggregate) Apply(events []EventModel) error {
    for _, e := range events {
        switch e.Type {
        case EventAccountOpened:
            a.IsOpen = true
            
        case EventMoneyDeposited, EventTransferRefunded, EventTransferDeposited:
            // Các event này đều TĂNG balance
            var amount int64
            
            if e.Type == EventTransferDeposited {
                var t TransferEvent
                json.Unmarshal(e.Payload, &t)
                amount = t.Amount
            } else if e.Type == EventTransferRefunded {
                var t TransferRefunded
                json.Unmarshal(e.Payload, &t)
                amount = t.Amount
            } else {
                var p MoneyMoved
                json.Unmarshal(e.Payload, &p)
                amount = p.Amount
            }
            
            a.Balance += amount
            
        case EventMoneyWithdrawn, EventTransferStarted:
            // Các event này đều GIẢM balance
            var amount int64
            
            if e.Type == EventTransferStarted {
                var t TransferEvent
                json.Unmarshal(e.Payload, &t)
                amount = t.Amount
            } else {
                var p MoneyMoved
                json.Unmarshal(e.Payload, &p)
                amount = p.Amount
            }
            
            a.Balance -= amount
            
        case EventAccountFrozen:
            a.IsFrozen = true
            
        case EventAccountUnfrozen:
            a.IsFrozen = false
        }
        
        // Update version sau mỗi event
        if e.Sequence > a.Version {
            a.Version = e.Sequence
        }
    }
    return nil
}
```

**Cách hoạt động:**

```go
// Tạo aggregate mới (empty state)
agg := NewAccountAggregate(uuid.MustParse("..."))
// agg.Balance = 0, agg.Version = 0, agg.IsOpen = false

// Load events từ database
events := []EventModel{
    {Sequence: 1, Type: EventAccountOpened, ...},
    {Sequence: 2, Type: EventMoneyDeposited, Payload: {Amount: 1000}},
    {Sequence: 3, Type: EventMoneyWithdrawn, Payload: {Amount: 200}},
}

// Replay events
agg.Apply(events)

// Kết quả:
// agg.Balance = 800
// agg.Version = 3
// agg.IsOpen = true
```

**Tại sao cần Apply()?**
- Để rebuild state từ events
- Mỗi lần load aggregate, phải replay events
- Snapshot giúp tối ưu (không cần replay từ đầu)

---

## Tổng Kết Domain Layer

### Nguyên Tắc Thiết Kế

1. **Pure Functions**: Không có side effects
2. **Immutable Events**: Events không bao giờ thay đổi
3. **Business Rules First**: Logic nghiệp vụ rõ ràng
4. **Technology Agnostic**: Không phụ thuộc infrastructure

### Flow Tổng Quát

```
Command → Validate → Create Event → Return
                ↓
         (Không thay đổi state!)
                ↓
    Infrastructure save event
                ↓
         Apply event → Update state
```

### Tại Sao Thiết Kế Như Vậy?

1. **Testability**: Test domain logic mà không cần database
2. **Audit Trail**: Có đầy đủ lịch sử thay đổi
3. **Time Travel**: Có thể xem state tại bất kỳ thời điểm nào
4. **Debugging**: Biết chính xác điều gì đã xảy ra
5. **Compliance**: Đáp ứng yêu cầu audit (ngân hàng, tài chính)

---

## Tiếp Theo

Trong document tiếp theo, tôi sẽ phân tích:
- **Application Layer**: Cách orchestrate domain logic
- **Event Store**: Cách lưu events vào Firestore
- **Saga Manager**: Cách xử lý distributed transactions
