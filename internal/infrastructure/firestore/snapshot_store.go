package firestore

import (
	"context"
	"encoding/json"

	"cloud.google.com/go/firestore"
	"github.com/google/uuid"
	"github.com/khoahotran/event-driven-core-banking/internal/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type SnapshotStore struct {
	client *firestore.Client
}

func NewSnapshotStore(client *firestore.Client) *SnapshotStore {
	return &SnapshotStore{client: client}
}

func (s *SnapshotStore) SaveSnapshot(ctx context.Context, aggregate *domain.AccountAggregate) error {
	// Serialize aggregate to JSON
	data, err := json.Marshal(aggregate)
	if err != nil {
		return err
	}

	_, err = s.client.Collection("snapshots").Doc(aggregate.ID.String()).Set(ctx, map[string]interface{}{
		"aggregate_id": aggregate.ID.String(),
		"version":      aggregate.Version,
		"payload":      data,
	})
	return err
}

func (s *SnapshotStore) LoadSnapshot(ctx context.Context, aggregateID uuid.UUID) (*domain.AccountAggregate, error) {
	snap, err := s.client.Collection("snapshots").Doc(aggregateID.String()).Get(ctx)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, nil
		}
		return nil, err
	}

	payload, ok := snap.Data()["payload"].([]byte)
	if !ok {
		return nil, nil // Invalid data
	}

	var agg domain.AccountAggregate
	if err := json.Unmarshal(payload, &agg); err != nil {
		return nil, err
	}

	return &agg, nil
}
