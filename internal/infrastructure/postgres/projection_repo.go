package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ProjectionRepository for Account Projections (Read Model)
type ProjectionRepository struct {
	db *pgxpool.Pool
}

func NewProjectionRepository(db *pgxpool.Pool) *ProjectionRepository {
	return &ProjectionRepository{db: db}
}

func (r *ProjectionRepository) UpsertAccount(ctx context.Context, accountID uuid.UUID, owner string, balance int64, version uint64) error {
	query := `
		INSERT INTO account_projections (account_id, owner, balance, last_sequence, updated_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (account_id) DO UPDATE
		SET balance = $3, last_sequence = $4, updated_at = $5
		WHERE account_projections.last_sequence < $4`

	_, err := r.db.Exec(ctx, query, accountID, owner, balance, version, time.Now())
	return err
}

func (r *ProjectionRepository) UpdateBalance(ctx context.Context, accountID uuid.UUID, delta int64, version uint64) error {
	// Only update if new version is greater than current (Idempotency)
	query := `
		UPDATE account_projections
		SET balance = balance + $2, last_sequence = $3, updated_at = $4
		WHERE account_id = $1 AND last_sequence < $3`

	_, err := r.db.Exec(ctx, query, accountID, delta, version, time.Now())
	return err
}

func (r *ProjectionRepository) UpdateStatus(ctx context.Context, accountID uuid.UUID, isFrozen bool, version uint64) error {
	query := `
		UPDATE account_projections
		SET is_frozen = $2, last_sequence = $3, updated_at = $4
		WHERE account_id = $1 AND last_sequence < $3`
	_, err := r.db.Exec(ctx, query, accountID, isFrozen, version, time.Now())
	return err
}

func (r *ProjectionRepository) GetAccount(ctx context.Context, accountID uuid.UUID) (owner string, balance int64, isFrozen bool, err error) {
	query := `SELECT owner, balance, is_frozen FROM account_projections WHERE account_id = $1`
	err = r.db.QueryRow(ctx, query, accountID).Scan(&owner, &balance, &isFrozen)
	return
}

func (r *ProjectionRepository) GetAllAccounts(ctx context.Context) ([]struct {
	ID       uuid.UUID
	Owner    string
	Balance  int64
	IsFrozen bool
}, error) {
	query := `SELECT account_id, owner, balance, is_frozen FROM account_projections`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var accounts []struct {
		ID       uuid.UUID
		Owner    string
		Balance  int64
		IsFrozen bool
	}

	for rows.Next() {
		var a struct {
			ID       uuid.UUID
			Owner    string
			Balance  int64
			IsFrozen bool
		}
		if err := rows.Scan(&a.ID, &a.Owner, &a.Balance, &a.IsFrozen); err != nil {
			return nil, err
		}
		accounts = append(accounts, a)
	}
	return accounts, nil
}
