package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/khoahotran/event-driven-core-banking/internal/domain"
	"github.com/khoahotran/event-driven-core-banking/internal/infrastructure/firestore"
)

type SagaManager struct {
	eventStore      *firestore.EventStore
	accountSvc      *AccountService
	checkpointStore *firestore.CheckpointStore
	workerID        string
	lastID          int64
	quit            chan struct{}
	wg              sync.WaitGroup
}

func NewSagaManager(es *firestore.EventStore, as *AccountService, cs *firestore.CheckpointStore) *SagaManager {
	return &SagaManager{
		eventStore:      es,
		accountSvc:      as,
		checkpointStore: cs,
		workerID:        "saga_manager",
		lastID:          0,
		quit:            make(chan struct{}),
	}
}

func (s *SagaManager) Start() {
	// Load checkpoint
	lastID, err := s.checkpointStore.Load(context.Background(), s.workerID)
	if err != nil {
		slog.Warn("Saga failed to load checkpoint", "error", err)
	} else {
		s.lastID = lastID
		slog.Info("Saga resumed", "event_id", s.lastID)
	}

	s.wg.Add(1)
	go s.run()
	slog.Info("Saga Manager Started")
}

func (s *SagaManager) Stop() {
	close(s.quit)
	s.wg.Wait()
	slog.Info("Saga Manager Stopped")
}

func (s *SagaManager) run() {
	defer s.wg.Done()

	s.processEvents()

	notifyCh, err := s.eventStore.Subscribe(context.Background())
	if err != nil {
		slog.Warn("Saga failed to subscribe, falling back to polling", "error", err)
	}

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-s.quit:
			return
		case <-notifyCh:
			s.processEvents()
		case <-ticker.C:
			s.processEvents()
		}
	}
}

func (s *SagaManager) processEvents() {
	ctx := context.Background()
	// Fetch new events
	events, err := s.eventStore.GetNewEvents(ctx, s.lastID, 100)
	if err != nil {
		slog.Error("Saga poll error", "error", err)
		return
	}

	for _, event := range events {
		s.handleEvent(ctx, event)
		if event.ID > s.lastID {
			s.lastID = event.ID
		}
	}
	// Save checkpoint
	if len(events) > 0 {
		if err := s.checkpointStore.Save(ctx, s.workerID, s.lastID); err != nil {
			slog.Error("Saga failed to save checkpoint", "error", err)
		}
	}
}

func (s *SagaManager) handleEvent(ctx context.Context, event domain.EventModel) {
	// Unique Command ID generation for Idempotency
	// Use {EventID}-{Reason} as deterministic CommandID

	switch event.Type {
	case domain.EventTransferStarted:
		// A started transfer -> Credit B
		var p domain.TransferEvent
		if err := json.Unmarshal(event.Payload, &p); err != nil {
			slog.Error("Saga invalid payload", "type", event.Type, "error", err)
			return
		}

		slog.Info("[SAGA] TransferStarted", "tx_id", p.TransactionID, "from", p.FromAccount, "to", p.ToAccount, "amount", p.Amount)

		cmdID := fmt.Sprintf("saga-credit-%s", p.TransactionID)

		// Call AccountService to Credit B
		err := s.accountSvc.ReceiveTransfer(ctx, p.ToAccount, p.FromAccount, p.Amount, p.TransactionID, cmdID)
		if err != nil {
			slog.Error("[SAGA] Credit failed, initiating rollback", "tx_id", p.TransactionID, "error", err)

			// Append Fail Event to B (or Saga log).
			failCmdID := fmt.Sprintf("saga-fail-%s", p.TransactionID)

			// Try to log failure on B
			_ = s.accountSvc.FailTransfer(ctx, p.ToAccount, p.TransactionID, err.Error(), failCmdID)

			// Then Trigger Refund on A
			refundCmdID := fmt.Sprintf("saga-refund-%s", p.TransactionID)
			if rErr := s.accountSvc.RefundTransfer(ctx, p.FromAccount, p.Amount, p.TransactionID, refundCmdID); rErr != nil {
				slog.Error("[SAGA-CRITICAL] Refund failed", "tx_id", p.TransactionID, "error", rErr)
			} else {
				slog.Info("[SAGA] Refund initiated", "tx_id", p.TransactionID)
			}
		} else {
			slog.Info("[SAGA] Credit success", "tx_id", p.TransactionID)
		}

	case domain.EventTransferFailed:
		var p domain.TransferFailed
		if err := json.Unmarshal(event.Payload, &p); err != nil {
			return
		}
		slog.Info("[SAGA] TransferFailed detected, ensuring refund", "tx_id", p.TransactionID)

		// Let's implement Lookup.
		originEvent, err := s.lookupTransferStarted(ctx, p.TransactionID)
		if err != nil {
			slog.Error("[SAGA] Could not find original TransferStarted", "tx_id", p.TransactionID, "error", err)
			return
		}

		var originalPayload domain.TransferEvent
		json.Unmarshal(originEvent.Payload, &originalPayload)

		refundCmdID := fmt.Sprintf("saga-refund-%s", p.TransactionID)
		if err := s.accountSvc.RefundTransfer(ctx, originalPayload.FromAccount, originalPayload.Amount, p.TransactionID, refundCmdID); err != nil {
			slog.Error("[SAGA] Refund failed", "error", err)
		}
	}
}

// Helper to find the Start event
func (s *SagaManager) lookupTransferStarted(ctx context.Context, txID uuid.UUID) (*domain.EventModel, error) {
	return nil, errors.New("lookup not implemented")
}
