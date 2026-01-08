package firestore

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/google/uuid"
	"github.com/khoahotran/event-driven-core-banking/internal/domain"
	"google.golang.org/api/iterator"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type EventStore struct {
	client *firestore.Client
}

func NewEventStore(client *firestore.Client) *EventStore {
	return &EventStore{client: client}
}

// Global Sequence Document
const globalStatsDoc = "global/stats"

// Append inserts a new event transactionally
func (r *EventStore) Append(ctx context.Context, event *domain.EventModel) error {
	return r.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		// 1. Idempotency Check
		// Extract command_id from metadata
		var metadata map[string]interface{}
		if len(event.Metadata) > 0 {
			if err := json.Unmarshal(event.Metadata, &metadata); err == nil {
				if cmdID, ok := metadata["command_id"].(string); ok && cmdID != "" {
					cmdRef := r.client.Collection("processed_commands").Doc(cmdID)
					snap, err := tx.Get(cmdRef)
					if err == nil && snap.Exists() {
						slog.Info("Command already processed (Firestore)", "command_id", cmdID)
						return nil // Idempotent success
					} else if status.Code(err) != codes.NotFound {
						return err
					}
					// If not found, we will create it at the end
				}
			}
		}

		// 2. Optimistic Concurrency Control (Aggregate Version)
		aggRef := r.client.Collection("aggregates").Doc(event.AggregateID.String())
		aggSnap, err := tx.Get(aggRef)
		var currentVersion uint64 = 0

		if err != nil {
			if status.Code(err) != codes.NotFound {
				return err
			}
			// Aggregate doesn't exist yet, version 0
		} else {
			if val, err := aggSnap.DataAt("version"); err == nil {
				// Firestore stores numbers as int64 usually
				if v, ok := val.(int64); ok {
					currentVersion = uint64(v)
				}
			}
		}

		// Expected sequence should be currentVersion + 1
		if event.Sequence != currentVersion+1 {
			return fmt.Errorf("concurrent modification: expected sequence %d, got %d", currentVersion+1, event.Sequence)
		}

		// 3. Global Sequence Incremented
		statsRef := r.client.Doc(globalStatsDoc)
		statsSnap, err := tx.Get(statsRef)
		var globalSeq int64 = 0
		if err == nil {
			if v, ok := statsSnap.Data()["sequence"].(int64); ok {
				globalSeq = v
			}
		} else if status.Code(err) != codes.NotFound {
			return err
		}

		globalSeq++
		event.ID = globalSeq // Assign Global ID
		event.CreatedAt = time.Now()

		// 4. Write Event
		eventRef := r.client.Collection("events").NewDoc()
		if err := tx.Create(eventRef, map[string]interface{}{
			"id":           event.ID,
			"aggregate_id": event.AggregateID.String(),
			"sequence":     int64(event.Sequence),
			"event_type":   event.Type,
			"payload":      []byte(event.Payload),
			// Firestore stores []byte as Bytes. Json RawMessage is []byte.
			"metadata":   event.Metadata,
			"created_at": event.CreatedAt,
		}); err != nil {
			return err
		}

		// 5. Update Aggregate Version
		if err := tx.Set(aggRef, map[string]interface{}{
			"version": int64(event.Sequence),
		}, firestore.MergeAll); err != nil {
			return err
		}

		// 6. Update Global Stats
		if err := tx.Set(statsRef, map[string]interface{}{
			"sequence": globalSeq,
		}, firestore.MergeAll); err != nil {
			return err
		}

		// 7. Save Processed Command
		if len(event.Metadata) > 0 {
			var metadata map[string]interface{}
			_ = json.Unmarshal(event.Metadata, &metadata)
			if cmdID, ok := metadata["command_id"].(string); ok && cmdID != "" {
				cmdRef := r.client.Collection("processed_commands").Doc(cmdID)
				if err := tx.Set(cmdRef, map[string]interface{}{
					"aggregate_id": event.AggregateID.String(),
					"created_at":   time.Now(),
				}); err != nil {
					return err
				}
			}
		}

		return nil
	})
}

// Load fetches events for aggregate
func (r *EventStore) Load(ctx context.Context, aggregateID uuid.UUID, startFromSequence uint64) ([]domain.EventModel, error) {
	iter := r.client.Collection("events").
		Where("aggregate_id", "==", aggregateID.String()).
		Where("sequence", ">", int64(startFromSequence)).
		OrderBy("sequence", firestore.Asc).
		Documents(ctx)

	var events []domain.EventModel
	for {
		doc, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, err
		}

		var e domain.EventModel
		doc.DataTo(&e) // This might require struct tags or manual mapping

		// Manual Mapping for safety
		data := doc.Data()
		e.ID = data["id"].(int64)
		e.AggregateID = uuid.MustParse(data["aggregate_id"].(string))
		e.Sequence = uint64(data["sequence"].(int64))
		e.Type = domain.EventType(data["event_type"].(string))

		if payload, ok := data["payload"].([]byte); ok {
			e.Payload = payload
		}
		if metadata, ok := data["metadata"].([]byte); ok {
			e.Metadata = metadata
		}
		if t, ok := data["created_at"].(time.Time); ok {
			e.CreatedAt = t
		}

		events = append(events, e)
	}
	return events, nil
}

// GetNewEvents for workers
func (r *EventStore) GetNewEvents(ctx context.Context, lastID int64, limit int) ([]domain.EventModel, error) {
	iter := r.client.Collection("events").
		Where("id", ">", lastID).
		OrderBy("id", firestore.Asc).
		Limit(limit).
		Documents(ctx)

	var events []domain.EventModel
	for {
		doc, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			slog.Error("GetNewEvents iterator error", "error", err)
			return nil, err
		}

		var e domain.EventModel
		data := doc.Data()

		if id, ok := data["id"].(int64); ok {
			e.ID = id
		}
		if aggID, ok := data["aggregate_id"].(string); ok {
			e.AggregateID = uuid.MustParse(aggID)
		}
		if seq, ok := data["sequence"].(int64); ok {
			e.Sequence = uint64(seq)
		}
		if et, ok := data["event_type"].(string); ok {
			e.Type = domain.EventType(et)
		}
		if payload, ok := data["payload"].([]byte); ok {
			e.Payload = payload
		}
		if metadata, ok := data["metadata"].([]byte); ok {
			e.Metadata = metadata
		}
		if t, ok := data["created_at"].(time.Time); ok {
			e.CreatedAt = t
		}
		events = append(events, e)
	}
	// slog.Info("GetNewEvents", "count", len(events), "lastID", lastID)
	return events, nil
}

// CheckCommandProcessed (O(1) Lookup)
func (r *EventStore) CheckCommandProcessed(ctx context.Context, aggregateID uuid.UUID, commandID string) (bool, error) {
	docRef := r.client.Collection("processed_commands").Doc(commandID)
	snap, err := docRef.Get(ctx)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return false, nil
		}
		return false, err
	}
	return snap.Exists(), nil
}

// Subscribe using Snapshots
func (r *EventStore) Subscribe(ctx context.Context) (chan struct{}, error) {
	ch := make(chan struct{}, 1)

	// Listen to changes on 'global/stats' to avoid listening to ALL events query?
	// Or listen to the 'events' collection query ordered by ID desc limit 1?
	// Listening to 'events' is better but might get expensive if many events.
	// Listening to 'global/stats' document is O(1) listener.
	// When 'sequence' changes, we wake up.

	it := r.client.Doc(globalStatsDoc).Snapshots(ctx)

	go func() {
		defer close(ch)
		for {
			_, err := it.Next()
			if err != nil {
				// Context cancelled or other error
				return
			}
			// Verify it's not the initial snapshot (or just notify anyway)
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}()

	return ch, nil
}
