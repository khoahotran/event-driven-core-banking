package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/khoahotran/event-driven-core-banking/internal/domain"
)

type EventStore struct {
	db *pgxpool.Pool
}

func NewEventStore(db *pgxpool.Pool) *EventStore {
	return &EventStore{db: db}
}

// Append inserts a new event into the store.
// It uses the sequence number to enforce Optimistic Concurrency Control.
// Append inserts a new event into the store.
// It uses the sequence number to enforce Optimistic Concurrency Control.
func (r *EventStore) Append(ctx context.Context, event *domain.EventModel) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// 1. Insert Event
	queryEvents := `
		INSERT INTO events (aggregate_id, sequence, event_type, payload, metadata, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id`

	// We scan ID just to be sure, though simpler Exec is fine.
	// Note: We need to handle potential specific specific errors like Unique Violation here manually if we want custom message,
	// but standard pgx error handling usually bubbles up.

	_, err = tx.Exec(ctx, queryEvents,
		event.AggregateID,
		event.Sequence,
		event.Type,
		event.Payload,
		event.Metadata,
		time.Now(), // Or event.CreatedAt if set
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" { // Unique violation on (aggregate_id, sequence)
			return fmt.Errorf("concurrent modification error for aggregate %s sequence %d", event.AggregateID, event.Sequence)
		}
		return err
	}

	// 2. Insert Command ID for Idempotency (if present in metadata)
	// Extract command_id from metadata (which is JSONB)
	// We do this via parsing or just assuming caller ensures uniqueness?
	// The robust way involves parsing.
	// For performance, maybe we passed CommandID explicitly?
	// The current signature is Append(event).
	// Let's assume metadata ALWAYS has "command_id".
	// But parsing JSON here is costly?
	// Actually, we can do it in SQL if we trust the JSON structure, OR we parse it in Go.
	// Let's parse in Go, it's safer.

	// Optimized: extracting command_id from the map before marshalling would be better in Service layer.
	// But here we have []byte Metadata.
	// Let's defer to a helper or doing a quick check.
	// Or: INSERT INTO processed_commands ... SELECT ... FROM jsonb_to_record(...)
	// "INSERT INTO processed_commands (command_id, aggregate_id) VALUES ( metadata->>'command_id', aggregate_id ) ON CONFLICT DO NOTHING"

	queryCmd := `
		INSERT INTO processed_commands (command_id, aggregate_id)
		VALUES ($1 ->> 'command_id', $2)
		ON CONFLICT (command_id) DO NOTHING`
	// Note: strict idempotency might require failing here?
	// But Service layer already Checked.
	// We insert here to "Seal" the command.

	_, err = tx.Exec(ctx, queryCmd, event.Metadata, event.AggregateID)
	if err != nil {
		return fmt.Errorf("failed to record command_id: %w", err)
	}

	return tx.Commit(ctx)
}

// Load fetches all events for a given aggregate ID, ordered by sequence.
// Optional: startFromSequence to load only events after a snapshot.
func (r *EventStore) Load(ctx context.Context, aggregateID uuid.UUID, startFromSequence uint64) ([]domain.EventModel, error) {
	query := `
		SELECT id, aggregate_id, sequence, event_type, payload, metadata, created_at
		FROM events
		WHERE aggregate_id = $1 AND sequence > $2
		ORDER BY sequence ASC`

	rows, err := r.db.Query(ctx, query, aggregateID, startFromSequence)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []domain.EventModel
	for rows.Next() {
		var e domain.EventModel
		if err := rows.Scan(&e.ID, &e.AggregateID, &e.Sequence, &e.Type, &e.Payload, &e.Metadata, &e.CreatedAt); err != nil {
			return nil, err
		}
		events = append(events, e)
	}

	return events, nil
}

// GetNewEvents fetches global events for workers (Projection/Saga)
func (r *EventStore) GetNewEvents(ctx context.Context, lastID int64, limit int) ([]domain.EventModel, error) {
	if limit <= 0 {
		limit = 100
	}
	query := `
		SELECT id, aggregate_id, sequence, event_type, payload, metadata, created_at
		FROM events
		WHERE id > $1
		ORDER BY id ASC
		LIMIT $2`

	rows, err := r.db.Query(ctx, query, lastID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []domain.EventModel
	for rows.Next() {
		var e domain.EventModel
		if err := rows.Scan(&e.ID, &e.AggregateID, &e.Sequence, &e.Type, &e.Payload, &e.Metadata, &e.CreatedAt); err != nil {
			return nil, err
		}
		events = append(events, e)
	}

	return events, nil
}

// CheckCommandProcessed checks if a command ID has already been processed for this aggregate
// to ensure Idempotency.
func (r *EventStore) CheckCommandProcessed(ctx context.Context, aggregateID uuid.UUID, commandID string) (bool, error) {
	if commandID == "" {
		return false, nil
	}

	// O(1) Lookup in dedicated table
	query := `SELECT 1 FROM processed_commands WHERE command_id = $1 LIMIT 1`

	var exists int
	err := r.db.QueryRow(ctx, query, commandID).Scan(&exists)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// Subscribe waits for a notification on 'events_channel'
// Returns a channel that signals when an event occurs.
func (r *EventStore) Subscribe(ctx context.Context) (chan struct{}, error) {
	// We need a dedicated connection for Listen
	conn, err := r.db.Acquire(ctx)
	if err != nil {
		return nil, err
	}

	ch := make(chan struct{}, 1)

	go func() {
		defer conn.Release()
		defer close(ch)

		_, err := conn.Exec(ctx, "LISTEN events_channel")
		if err != nil {
			fmt.Printf("Error listening: %v\n", err)
			return
		}

		for {
			if ctx.Err() != nil {
				return
			}

			// WaitForNotification blocks
			_, err := conn.Conn().WaitForNotification(ctx)
			if err != nil {
				if ctx.Err() != nil {
					return // Context cancelled
				}
				// Connection error? Retry or Exit?
				// For resilience, looping might be needed but requires re-acquiring.
				// For this MVP, we exit and let worker Poll-fallback handle it or restart.
				fmt.Printf("WaitForNotification error: %v\n", err)
				return
			}

			// Signal
			select {
			case ch <- struct{}{}:
			default:
				// Channel full, consumer hasn't picked up yet, which is fine (level triggered)
			}
		}
	}()

	return ch, nil
}
