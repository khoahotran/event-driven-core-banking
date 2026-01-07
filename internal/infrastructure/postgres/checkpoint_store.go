package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type CheckpointStore struct {
	db *pgxpool.Pool
}

func NewCheckpointStore(db *pgxpool.Pool) *CheckpointStore {
	return &CheckpointStore{db: db}
}

func (s *CheckpointStore) Save(ctx context.Context, workerID string, lastID int64) error {
	query := `
		INSERT INTO worker_checkpoints (worker_id, last_sequence, updated_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (worker_id) DO UPDATE
		SET last_sequence = $2, updated_at = $3`
	_, err := s.db.Exec(ctx, query, workerID, lastID, time.Now())
	return err
}

func (s *CheckpointStore) Load(ctx context.Context, workerID string) (int64, error) {
	query := `SELECT last_sequence FROM worker_checkpoints WHERE worker_id = $1`
	var lastID int64
	err := s.db.QueryRow(ctx, query, workerID).Scan(&lastID)
	if err != nil {
		// If not found, return 0 (start from beginning)
		return 0, nil
	}
	return lastID, nil
}
