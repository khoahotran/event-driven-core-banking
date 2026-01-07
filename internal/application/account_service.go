package application

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/khoahotran/event-driven-core-banking/internal/domain"
	"github.com/khoahotran/event-driven-core-banking/internal/infrastructure/monitoring"
	"github.com/khoahotran/event-driven-core-banking/internal/infrastructure/postgres"
)

type AccountService struct {
	eventStore    *postgres.EventStore
	snapshotStore *postgres.SnapshotStore
}

func NewAccountService(es *postgres.EventStore, ss *postgres.SnapshotStore) *AccountService {
	return &AccountService{
		eventStore:    es,
		snapshotStore: ss,
	}
}

// loadAggregate fetches history and rebuilds state
func (s *AccountService) loadAggregate(ctx context.Context, id uuid.UUID) (*domain.AccountAggregate, error) {
	agg := domain.NewAccountAggregate(id)

	// 1. Try load snapshot
	snapshot, err := s.snapshotStore.LoadSnapshot(ctx, id)
	if err == nil && snapshot != nil {
		agg = snapshot
	}

	// 2. Load events after snapshot version
	events, err := s.eventStore.Load(ctx, id, agg.Version)
	if err != nil {
		return nil, fmt.Errorf("load events failed: %w", err)
	}

	// 3. Apply events
	if err := agg.Apply(events); err != nil {
		return nil, fmt.Errorf("apply events failed: %w", err)
	}

	return agg, nil
}

// Helper to execute command, standard flow
func (s *AccountService) executeCommand(ctx context.Context, aggregateID uuid.UUID, commandID string, cmd func(*domain.AccountAggregate) (*domain.EventModel, error)) error {
	// 1. Idempotency Check
	processed, err := s.eventStore.CheckCommandProcessed(ctx, aggregateID, commandID)
	if err != nil {
		return err
	}
	if processed {
		slog.Info("Command already processed", "command_id", commandID, "aggregate_id", aggregateID)
		return nil // Return success (idempotent)
	}

	// 2. Load Aggregate
	agg, err := s.loadAggregate(ctx, aggregateID)
	if err != nil {
		return err
	}

	// 3. Execute Logic
	event, err := cmd(agg)
	if err != nil {
		return err // Business error
	}

	// 4. Save Event (OCC inside)
	if err := s.eventStore.Append(ctx, event); err != nil {
		// If concurrent modification, we should Retry!
		// But for simplicity in this mini-project, we return error and let client retry.
		return err
	}

	// 5. Snapshot Strategy (Every 100 versions)
	if event.Sequence%100 == 0 {
		// Update state with new event to save fresh snapshot
		agg.Apply([]domain.EventModel{*event})
		go func() {
			// Run in background, logging error if fails
			if err := s.snapshotStore.SaveSnapshot(context.Background(), agg); err != nil {
				slog.Error("Failed to save snapshot", "aggregate_id", agg.ID, "error", err)
			}
		}()
	}

	return nil
}

func (s *AccountService) OpenAccount(ctx context.Context, id uuid.UUID, owner string, cmdID string) error {
	return s.executeCommand(ctx, id, cmdID, func(agg *domain.AccountAggregate) (*domain.EventModel, error) {
		return agg.OpenAccount(owner, cmdID)
	})
}

func (s *AccountService) Deposit(ctx context.Context, id uuid.UUID, amount int64, cmdID string) error {
	err := s.executeCommand(ctx, id, cmdID, func(agg *domain.AccountAggregate) (*domain.EventModel, error) {
		return agg.Deposit(amount, cmdID)
	})
	if err == nil {
		monitoring.MoneyInTotal.Add(float64(amount))
	}
	return err
}

func (s *AccountService) Withdraw(ctx context.Context, id uuid.UUID, amount int64, cmdID string) error {
	err := s.executeCommand(ctx, id, cmdID, func(agg *domain.AccountAggregate) (*domain.EventModel, error) {
		return agg.Withdraw(amount, cmdID)
	})
	if err == nil {
		monitoring.MoneyOutTotal.Add(float64(amount))
	}
	return err
}

func (s *AccountService) StartTransfer(ctx context.Context, fromID, toID uuid.UUID, amount int64, txID uuid.UUID, cmdID string) error {
	return s.executeCommand(ctx, fromID, cmdID, func(agg *domain.AccountAggregate) (*domain.EventModel, error) {
		return agg.StartTransfer(toID, amount, txID, cmdID)
	})
}

func (s *AccountService) ReceiveTransfer(ctx context.Context, toID, fromID uuid.UUID, amount int64, txID uuid.UUID, cmdID string) error {
	return s.executeCommand(ctx, toID, cmdID, func(agg *domain.AccountAggregate) (*domain.EventModel, error) {
		return agg.ReceiveTransfer(amount, txID, fromID, cmdID)
	})
}

func (s *AccountService) FailTransfer(ctx context.Context, accountID uuid.UUID, txID uuid.UUID, reason string, cmdID string) error {
	return s.executeCommand(ctx, accountID, cmdID, func(agg *domain.AccountAggregate) (*domain.EventModel, error) {
		return agg.FailTransfer(txID, reason, cmdID)
	})
}

func (s *AccountService) RefundTransfer(ctx context.Context, accountID uuid.UUID, amount int64, txID uuid.UUID, cmdID string) error {
	return s.executeCommand(ctx, accountID, cmdID, func(agg *domain.AccountAggregate) (*domain.EventModel, error) {
		return agg.RefundTransfer(amount, txID, cmdID)
	})
}

func (s *AccountService) FreezeAccount(ctx context.Context, accountID uuid.UUID, reason string, cmdID string) error {
	return s.executeCommand(ctx, accountID, cmdID, func(agg *domain.AccountAggregate) (*domain.EventModel, error) {
		return agg.FreezeAccount(reason, cmdID)
	})
}
