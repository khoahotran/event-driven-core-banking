package application

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/khoahotran/event-driven-core-banking/internal/domain"
	"github.com/khoahotran/event-driven-core-banking/internal/infrastructure/firestore"
)

type ProjectionWorker struct {
	eventStore      *firestore.EventStore
	projectionRepo  *firestore.ProjectionRepository
	checkpointStore *firestore.CheckpointStore
	workerID        string
	lastID          int64
	quit            chan struct{}
	wg              sync.WaitGroup
}

func NewProjectionWorker(es *firestore.EventStore, pr *firestore.ProjectionRepository, cs *firestore.CheckpointStore) *ProjectionWorker {
	return &ProjectionWorker{
		eventStore:      es,
		projectionRepo:  pr,
		checkpointStore: cs,
		workerID:        "projection_worker",
		lastID:          0, // Should load from checkpoint
		quit:            make(chan struct{}),
	}
}

func (w *ProjectionWorker) Start() {
	// Load checkpoint
	lastID, err := w.checkpointStore.Load(context.Background(), w.workerID)
	if err != nil {
		slog.Warn("Projection failed to load checkpoint", "error", err)
	} else {
		w.lastID = lastID
		slog.Info("Projection resumed", "event_id", w.lastID)
	}

	w.wg.Add(1)
	go w.run()
	slog.Info("Projection Worker Started")
}

func (w *ProjectionWorker) Stop() {
	close(w.quit)
	w.wg.Wait()
	slog.Info("Projection Worker Stopped")
}

func (w *ProjectionWorker) run() {
	defer w.wg.Done()

	// Initial poll to catch up
	w.processBatch()

	// Subscribe to notifications
	notifyCh, err := w.eventStore.Subscribe(context.Background())
	if err != nil {
		slog.Warn("Projection failed to subscribe, falling back to polling", "error", err)
		notifyCh = make(chan struct{}) // deadlock channel, effective disable
	}

	// Ticker for fallback/cleanup (e.g. missed notifications)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-w.quit:
			return
		case <-notifyCh:
			// Notification received, wake up!
			w.processBatch()
		case <-ticker.C:
			// Periodic check just in case
			w.processBatch()
		}
	}
}

func (w *ProjectionWorker) processBatch() {
	ctx := context.Background()
	events, err := w.eventStore.GetNewEvents(ctx, w.lastID, 100)
	if err != nil {
		slog.Error("Projection fetch error", "error", err)
		return
	}

	for _, event := range events {
		if err := w.applyProjection(ctx, event); err != nil {
			slog.Error("Failed to project event", "event_id", event.ID, "error", err)
			continue
		}
		w.lastID = event.ID
	}

	if len(events) > 0 {
		if err := w.checkpointStore.Save(ctx, w.workerID, w.lastID); err != nil {
			slog.Error("Projection failed to save checkpoint", "error", err)
		}
	}
}

func (w *ProjectionWorker) applyProjection(ctx context.Context, event domain.EventModel) error {
	switch event.Type {
	case domain.EventAccountOpened:
		var p domain.AccountOpened
		json.Unmarshal(event.Payload, &p)
		slog.Info("Projection: Upserting Account", "account_id", event.AggregateID, "owner", p.Owner)
		err := w.projectionRepo.UpsertAccount(ctx, event.AggregateID, p.Owner, 0, event.Sequence)
		if err != nil {
			slog.Error("Projection: Upsert failed", "error", err)
			return err
		}
		return nil

	case domain.EventMoneyDeposited, domain.EventTransferDeposited, domain.EventTransferRefunded:
		var p domain.MoneyMoved
		if event.Type == domain.EventTransferDeposited {
			var t domain.TransferEvent
			json.Unmarshal(event.Payload, &t)
			p.Amount = t.Amount
		} else if event.Type == domain.EventTransferRefunded {
			var t domain.TransferRefunded
			json.Unmarshal(event.Payload, &t)
			p.Amount = t.Amount
		} else {
			json.Unmarshal(event.Payload, &p)
		}

		return w.projectionRepo.UpdateBalance(ctx, event.AggregateID, p.Amount, event.Sequence)

	case domain.EventAccountFrozen, domain.EventAccountUnfrozen:
		isFrozen := (event.Type == domain.EventAccountFrozen)
		return w.projectionRepo.UpdateStatus(ctx, event.AggregateID, isFrozen, event.Sequence)

	case domain.EventMoneyWithdrawn, domain.EventTransferStarted:
		// Similar logic
		var amount int64
		if event.Type == domain.EventTransferStarted {
			var t domain.TransferEvent
			json.Unmarshal(event.Payload, &t)
			amount = t.Amount
		} else {
			var p domain.MoneyMoved
			json.Unmarshal(event.Payload, &p)
			amount = p.Amount
		}

		// Withdraw = negative increment
		return w.projectionRepo.UpdateBalance(ctx, event.AggregateID, -amount, event.Sequence)
	}
	return nil
}
