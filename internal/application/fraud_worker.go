package application

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/khoahotran/event-driven-core-banking/internal/domain"
	"github.com/khoahotran/event-driven-core-banking/internal/infrastructure/monitoring"
	"github.com/khoahotran/event-driven-core-banking/internal/infrastructure/postgres"
)

// Simple In-Memory Sliding Window for Velocity Check
// Map: AccountID -> []Timestamp
type VelocityTracker struct {
	mu           sync.Mutex
	transactions map[uuid.UUID][]time.Time
	windowSize   time.Duration
	threshold    int
}

func NewVelocityTracker(window time.Duration, limit int) *VelocityTracker {
	return &VelocityTracker{
		transactions: make(map[uuid.UUID][]time.Time),
		windowSize:   window,
		threshold:    limit,
	}
}

// Add event timestamp and check if limit exceeded
func (v *VelocityTracker) TrackAndCheck(accountID uuid.UUID, timestamp time.Time) bool {
	v.mu.Lock()
	defer v.mu.Unlock()

	// 1. Add new timestamp
	history, exists := v.transactions[accountID]
	if !exists {
		history = []time.Time{}
	}
	history = append(history, timestamp)

	// 2. Prune old timestamps (sliding window)
	cutoff := timestamp.Add(-v.windowSize)
	validHistory := []time.Time{}
	for _, t := range history {
		if t.After(cutoff) {
			validHistory = append(validHistory, t)
		}
	}
	v.transactions[accountID] = validHistory

	// 3. Check limit
	return len(validHistory) > v.threshold
}

// Track Last Activity for Burst + Silence Rule
type SilenceTracker struct {
	mu           sync.Mutex
	lastActivity map[uuid.UUID]time.Time
}

func NewSilenceTracker() *SilenceTracker {
	return &SilenceTracker{
		lastActivity: make(map[uuid.UUID]time.Time),
	}
}

func (s *SilenceTracker) UpdateAndCheck(accountID uuid.UUID, current time.Time, threshold time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	last, exists := s.lastActivity[accountID]
	s.lastActivity[accountID] = current // Update to now

	if !exists {
		// First time seeing account, assume active or assume silence?
		// For safety, let's assume it's just a new account or we don't know.
		return false
	}

	if current.Sub(last) > threshold {
		return true // Was silent for longer than threshold
	}
	return false
}

type FraudWorker struct {
	eventStore      *postgres.EventStore
	accountSvc      *AccountService
	checkpointStore *postgres.CheckpointStore
	velocityTracker *VelocityTracker
	silenceTracker  *SilenceTracker
	workerID        string
	lastID          int64
	quit            chan struct{}
	wg              sync.WaitGroup
}

func NewFraudWorker(es *postgres.EventStore, as *AccountService, cs *postgres.CheckpointStore) *FraudWorker {
	// Rule: > 3 transactions in 10 seconds (Strict for testing)
	tracker := NewVelocityTracker(10*time.Second, 3)

	// Rule 2: Silence > 5 seconds (Simulated "30 days" for testing)
	sTracker := NewSilenceTracker()

	return &FraudWorker{
		eventStore:      es,
		accountSvc:      as,
		checkpointStore: cs,
		velocityTracker: tracker,
		silenceTracker:  sTracker,
		workerID:        "fraud_worker",
		lastID:          0,
		quit:            make(chan struct{}),
	}
}

func (w *FraudWorker) Start() {
	lastID, err := w.checkpointStore.Load(context.Background(), w.workerID)
	if err != nil {
		slog.Warn("Fraud Worker failed to load checkpoint", "error", err)
	} else {
		w.lastID = lastID
		slog.Info("Fraud Worker resumed", "event_id", w.lastID)
	}

	w.wg.Add(1)
	go w.run()
	slog.Info("Fraud Worker Started")
}

func (w *FraudWorker) Stop() {
	close(w.quit)
	w.wg.Wait()
	slog.Info("Fraud Worker Stopped")
}

func (w *FraudWorker) run() {
	defer w.wg.Done()

	// Initial Catch-up
	w.processEvents()

	notifyCh, err := w.eventStore.Subscribe(context.Background())
	if err != nil {
		slog.Warn("Fraud Worker failed to subscribe", "error", err)
	}

	// Fallback ticker (still good to have for reliability)
	// Even if notify works, a periodic sync ensures nothing missed.
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-w.quit:
			return
		case <-notifyCh:
			// Real-time Wake up!
			w.processEvents()
		case <-ticker.C:
			w.processEvents()
		}
	}
}

func (w *FraudWorker) processEvents() {
	ctx := context.Background()
	events, err := w.eventStore.GetNewEvents(ctx, w.lastID, 100)
	if err != nil {
		slog.Error("Fraud Worker poll error", "error", err)
		return
	}

	for _, event := range events {
		w.analyzeEvent(ctx, event)
		if event.ID > w.lastID {
			w.lastID = event.ID
		}
	}

	if len(events) > 0 {
		if err := w.checkpointStore.Save(ctx, w.workerID, w.lastID); err != nil {
			slog.Error("Fraud Worker failed to save checkpoint", "error", err)
		}
	}
}

func (w *FraudWorker) analyzeEvent(ctx context.Context, event domain.EventModel) {
	// Only analyze financial output transactions (Withdraw, Transfer)
	// We want to detect "Money leaving the account" fast.

	var accountID uuid.UUID
	isOutgoing := false

	switch event.Type {
	case domain.EventAccountFrozen:
		// Clean up tracker if account frozen? Not necessary but good optimizations.
		return
	case domain.EventMoneyWithdrawn:
		accountID = event.AggregateID
		isOutgoing = true
	case domain.EventTransferStarted:
		// Transfer Starts from AggregateID (Sender)
		accountID = event.AggregateID
		isOutgoing = true
	case domain.EventAccountOpened:
		// Initialize tracker logic logic if needed
		accountID = event.AggregateID
		// Just to update Last Activity so newly opened account isn't "silent"
		w.silenceTracker.UpdateAndCheck(accountID, event.CreatedAt, 0)
		return
	case domain.EventMoneyDeposited:
		// Deposit also counts as activity
		accountID = event.AggregateID
		w.silenceTracker.UpdateAndCheck(accountID, event.CreatedAt, 0)
		return
	}

	if isOutgoing {
		// 1. Check Silence Rule first
		// Test Constraint: Silence > 5 seconds
		isSilenceBroken := w.silenceTracker.UpdateAndCheck(accountID, event.CreatedAt, 5*time.Second)

		// 2. Check Velocity Rule
		isVelocityFraud := w.velocityTracker.TrackAndCheck(accountID, event.CreatedAt)

		// COMBINED RULE: Burst + Silence
		reason := ""
		shouldFreeze := false

		if isSilenceBroken && isVelocityFraud {
			reason = "CRITICAL: Burst activity detected after dormant period (>5s)"
			shouldFreeze = true
		} else if isVelocityFraud {
			reason = "Velocity Rule Violation: Too many transactions"
			shouldFreeze = true
		} else if isSilenceBroken {
			slog.Warn("[FRAUD-WARNING] Account detected waking up after silence", "account_id", accountID)
			// Might emit a "PotentialFraud" event logic here, but no Freeze yet.
		}

		if shouldFreeze {
			slog.Warn("[FRAUD-ALERT] Detected Fraud", "reason", reason, "account_id", accountID)

			// Increment Metric
			monitoring.FraudDetectedTotal.Inc()

			cmdID := fmt.Sprintf("fraud-freeze-%s-%d", accountID, event.Sequence)

			// Call AccountService to Freeze
			err := w.accountSvc.FreezeAccount(ctx, accountID, reason, cmdID)
			if err != nil {
				if err == domain.ErrAccountFrozen {
					// Already frozen, ignore
				} else {
					slog.Error("[FRAUD-ERROR] Failed to freeze account", "account_id", accountID, "error", err)
				}
			} else {
				slog.Info("[FRAUD-ACTION] Account FROZEN", "account_id", accountID, "reason", reason)
			}
		}
	}
}
