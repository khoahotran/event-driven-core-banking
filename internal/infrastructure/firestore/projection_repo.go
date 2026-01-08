package firestore

import (
	"context"
	"time"

	"cloud.google.com/go/firestore"
	"github.com/google/uuid"
	"google.golang.org/api/iterator"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ProjectionRepository for Firestore
type ProjectionRepository struct {
	client *firestore.Client
}

func NewProjectionRepository(client *firestore.Client) *ProjectionRepository {
	return &ProjectionRepository{client: client}
}

// Ensure Idempotency: "last_sequence < version" check inside transaction
func (r *ProjectionRepository) UpsertAccount(ctx context.Context, accountID uuid.UUID, owner string, balance int64, version uint64) error {
	docRef := r.client.Collection("accounts").Doc(accountID.String())

	return r.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(docRef)
		if err != nil && status.Code(err) != codes.NotFound {
			return err
		}

		if snap.Exists() {
			if lastSeq, ok := snap.Data()["last_sequence"].(int64); ok && uint64(lastSeq) >= version {
				return nil // Already updated
			}
		}

		return tx.Set(docRef, map[string]interface{}{
			"account_id":    accountID.String(),
			"owner":         owner,
			"balance":       balance,
			"last_sequence": int64(version),
			"updated_at":    time.Now(),
			"is_frozen":     false, // Default
		}, firestore.MergeAll)
	})
}

func (r *ProjectionRepository) UpdateBalance(ctx context.Context, accountID uuid.UUID, delta int64, version uint64) error {
	docRef := r.client.Collection("accounts").Doc(accountID.String())

	return r.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(docRef)
		if err != nil {
			return err
		}

		if lastSeq, ok := snap.Data()["last_sequence"].(int64); ok && uint64(lastSeq) >= version {
			return nil // Already updated
		}

		// Use Increment for balance
		return tx.Update(docRef, []firestore.Update{
			{Path: "balance", Value: firestore.Increment(delta)},
			{Path: "last_sequence", Value: int64(version)},
			{Path: "updated_at", Value: time.Now()},
		})
	})
}

func (r *ProjectionRepository) UpdateStatus(ctx context.Context, accountID uuid.UUID, isFrozen bool, version uint64) error {
	docRef := r.client.Collection("accounts").Doc(accountID.String())

	return r.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		snap, err := tx.Get(docRef)
		if err != nil {
			return err
		}

		if lastSeq, ok := snap.Data()["last_sequence"].(int64); ok && uint64(lastSeq) >= version {
			return nil // Already updated
		}

		return tx.Update(docRef, []firestore.Update{
			{Path: "is_frozen", Value: isFrozen},
			{Path: "last_sequence", Value: int64(version)},
			{Path: "updated_at", Value: time.Now()},
		})
	})
}

func (r *ProjectionRepository) GetAccount(ctx context.Context, accountID uuid.UUID) (owner string, balance int64, isFrozen bool, err error) {
	snap, err := r.client.Collection("accounts").Doc(accountID.String()).Get(ctx)
	if err != nil {
		return "", 0, false, err
	}

	data := snap.Data()
	owner, _ = data["owner"].(string)
	if b, ok := data["balance"].(int64); ok {
		balance = b
	}
	if f, ok := data["is_frozen"].(bool); ok {
		isFrozen = f
	}
	return
}

func (r *ProjectionRepository) GetAllAccounts(ctx context.Context) ([]struct {
	ID       uuid.UUID
	Owner    string
	Balance  int64
	IsFrozen bool
}, error) {
	iter := r.client.Collection("accounts").Documents(ctx)
	var accounts []struct {
		ID       uuid.UUID
		Owner    string
		Balance  int64
		IsFrozen bool
	}

	for {
		doc, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, err
		}

		var a struct {
			ID       uuid.UUID
			Owner    string
			Balance  int64
			IsFrozen bool
		}
		data := doc.Data()
		if idStr, ok := data["account_id"].(string); ok {
			a.ID = uuid.MustParse(idStr)
		}
		a.Owner, _ = data["owner"].(string)
		if b, ok := data["balance"].(int64); ok {
			a.Balance = b
		}
		if f, ok := data["is_frozen"].(bool); ok {
			a.IsFrozen = f
		}
		accounts = append(accounts, a)
	}
	return accounts, nil
}
