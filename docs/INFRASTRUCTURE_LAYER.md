# Infrastructure Layer - Firestore Implementation

## 📁 File: `internal/infrastructure/firestore/event_store.go`

### Tổng Quan
EventStore là **trái tim** của Event Sourcing system. Nó chịu trách nhiệm:
- Lưu events vào Firestore
- Đảm bảo Optimistic Concurrency Control
- Maintain global sequence
- Idempotency checking
- Real-time event streaming

---

## 1. Struct Definition

```go
type EventStore struct {
    client *firestore.Client  // Firestore connection
}

func NewEventStore(client *firestore.Client) *EventStore {
    return &EventStore{client: client}
}
```

**Tại sao chỉ có client?**
- Stateless design
- Dễ test (inject mock client)
- Thread-safe (Firestore client đã thread-safe)

---

## 2. Append() - Core Function

Đây là function **QUAN TRỌNG NHẤT** của hệ thống. Mọi thay đổi state đều qua đây.

### 2.1. Transaction Wrapper

```go
func (r *EventStore) Append(ctx context.Context, event *domain.EventModel) error {
    return r.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
        // All logic trong transaction
    })
}
```

**Tại sao dùng transaction?**
- **Atomicity**: Tất cả operations thành công hoặc tất cả fail
- **Consistency**: Không có partial updates
- **Isolation**: Concurrent transactions không conflict

**Ví dụ:**
```
Transaction 1:                Transaction 2:
Begin                         Begin
  Check version = 5             Check version = 5
  Write event (seq=6)           Write event (seq=6) ← Conflict!
  Update version = 6            
Commit ✅                      Rollback ❌
```

### 2.2. Bước 1: Idempotency Check

```go
// Extract command_id từ metadata
var metadata map[string]interface{}
if len(event.Metadata) > 0 {
    json.Unmarshal(event.Metadata, &metadata)
    if cmdID, ok := metadata["command_id"].(string); ok && cmdID != "" {
        // Check trong collection "processed_commands"
        cmdRef := r.client.Collection("processed_commands").Doc(cmdID)
        snap, err := tx.Get(cmdRef)
        
        if err == nil && snap.Exists() {
            // Command đã được xử lý rồi
            slog.Info("Command already processed", "command_id", cmdID)
            return nil  // Idempotent success
        }
    }
}
```

**Firestore Schema:**
```javascript
// Collection: processed_commands
// Document ID: command_id
{
  "aggregate_id": "uuid",
  "created_at": "2026-01-09T..."
}
```

**Tại sao cần idempotency?**

**Scenario: Network Retry**
```
Client                    Server
  |                         |
  |--POST /accounts-------->|
  |                         |--Save event-->Firestore ✅
  |<--X (timeout)-----------|
  |                         |
  |--POST /accounts (retry)->|
  |                         |--Check processed_commands
  |                         |--Found! Return success
  |<--201 Created-----------|
```

Không có idempotency → Account được tạo 2 lần!

### 2.3. Bước 2: Optimistic Concurrency Control

```go
// Đọc aggregate version hiện tại
aggRef := r.client.Collection("aggregates").Doc(event.AggregateID.String())
aggSnap, err := tx.Get(aggRef)

var currentVersion uint64 = 0
if err == nil {
    // Aggregate tồn tại, lấy version
    if val, err := aggSnap.DataAt("version"); err == nil {
        if v, ok := val.(int64); ok {
            currentVersion = uint64(v)
        }
    }
} else if status.Code(err) != codes.NotFound {
    return err  // Real error, không phải "not found"
}
// Nếu NotFound → currentVersion = 0 (aggregate mới)

// Check concurrent modification
if event.Sequence != currentVersion + 1 {
    return fmt.Errorf("concurrent modification: expected sequence %d, got %d", 
        currentVersion+1, event.Sequence)
}
```

**Firestore Schema:**
```javascript
// Collection: aggregates
// Document ID: aggregate_id
{
  "version": 5  // Current version
}
```

**Ví dụ Concurrent Modification:**

```
Time    Thread 1                        Thread 2
----    --------                        --------
T1      Load aggregate (version=5)      
T2                                      Load aggregate (version=5)
T3      Deposit(100)
T4      event.Sequence = 6
T5      tx.Get(aggRef) → version=5 ✅
T6      Check: 6 == 5+1 ✅
T7      Save event
T8      Update version = 6
T9      Commit ✅
T10                                     Withdraw(50)
T11                                     event.Sequence = 6 (stale!)
T12                                     tx.Get(aggRef) → version=6
T13                                     Check: 6 == 6+1 ❌
T14                                     Error: concurrent modification
T15                                     Rollback
T16                                     Retry: Load(version=6)
T17                                     Withdraw(50)
T18                                     event.Sequence = 7
T19                                     Save ✅
```

### 2.4. Bước 3: Global Sequence

```go
// Đọc global sequence counter
statsRef := r.client.Doc("global/stats")
statsSnap, err := tx.Get(statsRef)

var globalSeq int64 = 0
if err == nil {
    if v, ok := statsSnap.Data()["sequence"].(int64); ok {
        globalSeq = v
    }
}

// Increment
globalSeq++
event.ID = globalSeq  // Assign global ID
event.CreatedAt = time.Now()
```

**Tại sao cần global sequence?**

1. **Worker Polling**: Workers cần biết events mới
```sql
SELECT * FROM events WHERE id > last_processed_id ORDER BY id LIMIT 100
```

2. **Ordering**: Đảm bảo events được xử lý theo thứ tự
```
Event 1 (global_id=1): AccountOpened
Event 2 (global_id=2): MoneyDeposited
Event 3 (global_id=3): MoneyWithdrawn
```

3. **Checkpoint**: Workers lưu progress
```javascript
// Collection: checkpoints
{
  "worker_id": "projection_worker",
  "last_event_id": 42
}
```

**Firestore Schema:**
```javascript
// Document: global/stats
{
  "sequence": 1234  // Current global sequence
}
```

### 2.5. Bước 4: Write Event

```go
eventRef := r.client.Collection("events").NewDoc()
if err := tx.Create(eventRef, map[string]interface{}{
    "id":           event.ID,           // Global sequence
    "aggregate_id": event.AggregateID.String(),
    "sequence":     int64(event.Sequence),  // Per-aggregate sequence
    "event_type":   event.Type,
    "payload":      []byte(event.Payload),  // JSON bytes
    "metadata":     event.Metadata,
    "created_at":   event.CreatedAt,
}); err != nil {
    return err
}
```

**Tại sao dùng NewDoc()?**
- Auto-generate document ID
- Không cần lo collision

**Tại sao cast sang int64?**
```go
sequence: int64(event.Sequence)  // uint64 → int64
```
- Firestore không support uint64
- int64 đủ lớn (9,223,372,036,854,775,807)

**Firestore Schema:**
```javascript
// Collection: events
{
  "id": 1,                          // Global sequence
  "aggregate_id": "uuid-string",    // Account ID
  "sequence": 1,                    // Per-aggregate sequence
  "event_type": "AccountOpened",
  "payload": <bytes>,               // JSON encoded
  "metadata": <bytes>,              // JSON encoded
  "created_at": "2026-01-09T..."
}
```

### 2.6. Bước 5: Update Aggregate Version

```go
if err := tx.Set(aggRef, map[string]interface{}{
    "version": int64(event.Sequence),
}, firestore.MergeAll); err != nil {
    return err
}
```

**MergeAll là gì?**
- Nếu document chưa tồn tại → Create
- Nếu đã tồn tại → Update field "version"
- Không xóa fields khác

**Ví dụ:**
```javascript
// Before:
{
  "version": 5,
  "some_other_field": "value"
}

// After MergeAll:
{
  "version": 6,
  "some_other_field": "value"  // Giữ nguyên
}
```

### 2.7. Bước 6: Update Global Stats

```go
if err := tx.Set(statsRef, map[string]interface{}{
    "sequence": globalSeq,
}, firestore.MergeAll); err != nil {
    return err
}
```

### 2.8. Bước 7: Mark Command as Processed

```go
if cmdID, ok := metadata["command_id"].(string); ok && cmdID != "" {
    cmdRef := r.client.Collection("processed_commands").Doc(cmdID)
    if err := tx.Set(cmdRef, map[string]interface{}{
        "aggregate_id": event.AggregateID.String(),
        "created_at":   time.Now(),
    }); err != nil {
        return err
    }
}

return nil  // Transaction commit
```

**Tổng kết Transaction:**
```
BEGIN TRANSACTION
  1. Check processed_commands (idempotency)
  2. Check aggregate version (OCC)
  3. Increment global sequence
  4. Write event
  5. Update aggregate version
  6. Update global stats
  7. Mark command processed
COMMIT
```

**Nếu bất kỳ bước nào fail → Rollback tất cả**

---

## 3. Load() - Event Retrieval

```go
func (r *EventStore) Load(
    ctx context.Context,
    aggregateID uuid.UUID,
    startFromSequence uint64,  // Load từ sequence này trở đi
) ([]domain.EventModel, error) {
    
    // Query Firestore
    iter := r.client.Collection("events").
        Where("aggregate_id", "==", aggregateID.String()).
        Where("sequence", ">", int64(startFromSequence)).
        OrderBy("sequence", firestore.Asc).
        Documents(ctx)
    
    defer iter.Stop()
    
    var events []domain.EventModel
    for {
        doc, err := iter.Next()
        if err == iterator.Done {
            break
        }
        if err != nil {
            return nil, err
        }
        
        // Parse document
        data := doc.Data()
        
        var event domain.EventModel
        event.ID = data["id"].(int64)
        event.AggregateID = aggregateID
        event.Sequence = uint64(data["sequence"].(int64))
        event.Type = domain.EventType(data["event_type"].(string))
        event.Payload = data["payload"].([]byte)
        
        if meta, ok := data["metadata"].([]byte); ok {
            event.Metadata = meta
        }
        
        if ts, ok := data["created_at"].(time.Time); ok {
            event.CreatedAt = ts
        }
        
        events = append(events, event)
    }
    
    return events, nil
}
```

**Firestore Query:**
```javascript
events
  .where("aggregate_id", "==", "uuid")
  .where("sequence", ">", 0)
  .orderBy("sequence", "asc")
```

**Index Required:**
```
Collection: events
Fields:
  - aggregate_id (Ascending)
  - sequence (Ascending)
```

**Tại sao cần index?**
- Firestore yêu cầu index cho composite queries
- Không có index → Query fail trong production
- Simulator không cần index (auto-index)

**Ví dụ sử dụng:**
```go
// Load toàn bộ events
events, err := eventStore.Load(ctx, accountID, 0)

// Load từ snapshot (version 80)
events, err := eventStore.Load(ctx, accountID, 80)
// → Chỉ load events 81, 82, 83, ...
```

---

## 4. GetNewEvents() - Worker Polling

```go
func (r *EventStore) GetNewEvents(
    ctx context.Context,
    afterID int64,  // Global sequence
    limit int,
) ([]domain.EventModel, error) {
    
    iter := r.client.Collection("events").
        Where("id", ">", afterID).
        OrderBy("id", firestore.Asc).
        Limit(limit).
        Documents(ctx)
    
    // Same parsing logic...
    
    return events, nil
}
```

**Worker Usage:**
```go
// ProjectionWorker
lastProcessedID := 42

for {
    // Poll for new events
    newEvents, err := eventStore.GetNewEvents(ctx, lastProcessedID, 100)
    
    for _, event := range newEvents {
        // Process event
        projectionRepo.UpsertAccount(...)
        
        lastProcessedID = event.ID
    }
    
    // Save checkpoint
    checkpointStore.Save(ctx, "projection_worker", lastProcessedID)
    
    time.Sleep(1 * time.Second)
}
```

---

## 5. Subscribe() - Real-time Listeners

```go
func (r *EventStore) Subscribe(ctx context.Context) (chan struct{}, error) {
    notifyCh := make(chan struct{}, 10)  // Buffered channel
    
    // Firestore real-time listener
    go func() {
        defer close(notifyCh)
        
        // Listen to "events" collection
        iter := r.client.Collection("events").Snapshots(ctx)
        defer iter.Stop()
        
        for {
            snap, err := iter.Next()
            if err != nil {
                slog.Error("Subscribe error", "error", err)
                return
            }
            
            // Có thay đổi → Notify workers
            for _, change := range snap.Changes {
                if change.Kind == firestore.DocumentAdded {
                    select {
                    case notifyCh <- struct{}{}:
                        // Sent notification
                    default:
                        // Channel full, skip (workers sẽ poll anyway)
                    }
                }
            }
        }
    }()
    
    return notifyCh, nil
}
```

**Real-time Flow:**
```
Event saved
  ↓
Firestore triggers snapshot
  ↓
Subscribe() receives notification
  ↓
Send signal to notifyCh
  ↓
Workers wake up
  ↓
Workers call GetNewEvents()
  ↓
Process new events
```

**Tại sao cần cả Subscribe() VÀ GetNewEvents()?**

1. **Subscribe()**: Real-time, low latency
   - Event saved → Worker nhận ngay (< 1s)
   - Nhưng có thể miss events nếu worker restart

2. **GetNewEvents()**: Reliable, có checkpoint
   - Đảm bảo không miss events
   - Nhưng có delay (polling interval)

**Best of both worlds:**
```go
// Worker
notifyCh, _ := eventStore.Subscribe(ctx)
ticker := time.NewTicker(5 * time.Second)

for {
    select {
    case <-notifyCh:
        // Real-time notification
        processBatch()
    case <-ticker.C:
        // Fallback polling
        processBatch()
    }
}
```

---

## 6. CheckCommandProcessed() - Idempotency Helper

```go
func (r *EventStore) CheckCommandProcessed(
    ctx context.Context,
    aggregateID uuid.UUID,
    commandID string,
) (bool, error) {
    if commandID == "" {
        return false, nil
    }
    
    doc, err := r.client.Collection("processed_commands").
        Doc(commandID).
        Get(ctx)
    
    if err != nil {
        if status.Code(err) == codes.NotFound {
            return false, nil  // Chưa xử lý
        }
        return false, err  // Real error
    }
    
    return doc.Exists(), nil  // Đã xử lý
}
```

---

## 7. Performance Optimizations

### 7.1. Batch Writes (Future Enhancement)

```go
// Hiện tại: 1 event = 1 transaction
// Future: Batch multiple events

func (r *EventStore) AppendBatch(events []*domain.EventModel) error {
    batch := r.client.Batch()
    
    for _, event := range events {
        eventRef := r.client.Collection("events").NewDoc()
        batch.Create(eventRef, eventData)
    }
    
    _, err := batch.Commit(ctx)
    return err
}
```

### 7.2. Caching (Future Enhancement)

```go
// Cache recent events in memory
type EventStore struct {
    client *firestore.Client
    cache  *lru.Cache  // LRU cache
}

func (r *EventStore) Load(...) ([]EventModel, error) {
    // Check cache first
    if cached, ok := r.cache.Get(aggregateID); ok {
        return cached, nil
    }
    
    // Load from Firestore
    events, err := r.loadFromFirestore(...)
    
    // Cache result
    r.cache.Add(aggregateID, events)
    
    return events, err
}
```

---

## Tổng Kết Infrastructure Layer

### Design Decisions

1. **Firestore Transactions**: Đảm bảo consistency
2. **Global Sequence**: Cho worker polling
3. **Per-Aggregate Sequence**: Cho OCC
4. **Idempotency**: Processed commands collection
5. **Real-time + Polling**: Best of both worlds

### Trade-offs

| Aspect | Choice | Trade-off |
|--------|--------|-----------|
| Consistency | Strong (transactions) | Latency cao hơn eventual consistency |
| Indexing | Composite indexes | Setup phức tạp, nhưng query nhanh |
| Sequence | Global + Per-aggregate | Storage overhead, nhưng flexible |
| Idempotency | Separate collection | Extra write, nhưng reliable |

### Firestore Collections Summary

```
events/
  - id (global sequence)
  - aggregate_id
  - sequence (per-aggregate)
  - event_type
  - payload
  - metadata
  - created_at

aggregates/
  - version (for OCC)

processed_commands/
  - aggregate_id
  - created_at

global/
  stats:
    - sequence (global counter)

checkpoints/
  - last_event_id (worker progress)

accounts/ (Read Model)
  - account_id
  - owner
  - balance
  - is_frozen
  - last_sequence
  - updated_at
```
