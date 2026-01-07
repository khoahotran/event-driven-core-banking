package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/khoahotran/event-driven-core-banking/internal/domain"
)

type SnapshotStore struct {
	db *pgxpool.Pool
}

func NewSnapshotStore(db *pgxpool.Pool) *SnapshotStore {
	return &SnapshotStore{db: db}
}

// SaveSnapshot saves the aggregate state as a snapshot.
func (s *SnapshotStore) SaveSnapshot(ctx context.Context, aggregate *domain.AccountAggregate) error {
	// Serialize struct to JSON
	state, err := json.Marshal(aggregate)
	if err != nil {
		return fmt.Errorf("failed to marshal aggregate state: %w", err)
	}

	query := `
		INSERT INTO snapshots (aggregate_id, version, state, created_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (aggregate_id) DO UPDATE
		SET version = $2, state = $3, created_at = $4`

	_, err = s.db.Exec(ctx, query, aggregate.ID, aggregate.Version, state, time.Now())
	return err
}

// LoadSnapshot loads the latest snapshot for an aggregate.
// Returns nil, nil if no snapshot found.
func (s *SnapshotStore) LoadSnapshot(ctx context.Context, aggregateID uuid.UUID) (*domain.AccountAggregate, error) {
	query := `
		SELECT state, version
		FROM snapshots
		WHERE aggregate_id = $1`

	var state []byte
	var version uint64

	err := s.db.QueryRow(ctx, query, aggregateID).Scan(&state, &version)
	if err != nil {
		return nil, nil // Handle ErrNoRows at service layer or return nil here implying "start from 0"
	}

	var agg domain.AccountAggregate
	if err := json.Unmarshal(state, &agg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal snapshot: %w", err)
	}

	// Double check version match? Not strictly necessary if we trust valid JSON
	agg.Version = version

	return &agg, nil
}
