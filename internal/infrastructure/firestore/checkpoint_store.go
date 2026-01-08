package firestore

import (
	"context"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type CheckpointStore struct {
	client *firestore.Client
}

func NewCheckpointStore(client *firestore.Client) *CheckpointStore {
	return &CheckpointStore{client: client}
}

func (s *CheckpointStore) Save(ctx context.Context, workerID string, eventID int64) error {
	_, err := s.client.Collection("checkpoints").Doc(workerID).Set(ctx, map[string]interface{}{
		"last_event_id": eventID,
	})
	return err
}

func (s *CheckpointStore) Load(ctx context.Context, workerID string) (int64, error) {
	snap, err := s.client.Collection("checkpoints").Doc(workerID).Get(ctx)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return 0, nil
		}
		return 0, err
	}

	if val, ok := snap.Data()["last_event_id"].(int64); ok {
		return val, nil
	}
	return 0, nil
}
