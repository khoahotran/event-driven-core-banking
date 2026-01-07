package domain

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrAccountAlreadyOpen = errors.New("account already open")
	ErrAccountNotOpen     = errors.New("account not open")
	ErrInsufficientFunds  = errors.New("insufficient funds")
	ErrInvalidAmount      = errors.New("invalid amount")
)

type AccountAggregate struct {
	ID       uuid.UUID
	Balance  int64
	Version  uint64
	IsOpen   bool
	IsFrozen bool
}

var ErrAccountFrozen = errors.New("account is frozen")

func NewAccountAggregate(id uuid.UUID) *AccountAggregate {
	return &AccountAggregate{
		ID:      id,
		Balance: 0,
		Version: 0,
		IsOpen:  false,
	}
}

// Helper to create a new event with correct sequence
func (a *AccountAggregate) createEvent(eventType EventType, payload interface{}, meta map[string]interface{}) (*EventModel, error) {
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	metaBytes, err := json.Marshal(meta)
	if err != nil {
		return nil, err
	}

	return &EventModel{
		AggregateID: a.ID,
		Sequence:    a.Version + 1,
		Type:        eventType,
		Payload:     payloadBytes,
		Metadata:    metaBytes,
		CreatedAt:   time.Now(),
	}, nil
}

// --- COMMAND HANDLERS ---

func (a *AccountAggregate) OpenAccount(owner string, commandID string) (*EventModel, error) {
	if a.IsOpen {
		return nil, ErrAccountAlreadyOpen
	}

	payload := AccountOpened{Owner: owner}
	return a.createEvent(EventAccountOpened, payload, map[string]interface{}{"command_id": commandID})
}

func (a *AccountAggregate) Deposit(amount int64, commandID string) (*EventModel, error) {
	if !a.IsOpen {
		return nil, ErrAccountNotOpen
	}
	if a.IsFrozen {
		return nil, ErrAccountFrozen
	}
	if amount <= 0 {
		return nil, ErrInvalidAmount
	}

	payload := MoneyMoved{Amount: amount}
	return a.createEvent(EventMoneyDeposited, payload, map[string]interface{}{"command_id": commandID})
}

func (a *AccountAggregate) Withdraw(amount int64, commandID string) (*EventModel, error) {
	if !a.IsOpen {
		return nil, ErrAccountNotOpen
	}
	if a.IsFrozen {
		return nil, ErrAccountFrozen
	}
	if amount <= 0 {
		return nil, ErrInvalidAmount
	}
	if a.Balance < amount {
		return nil, ErrInsufficientFunds
	}

	payload := MoneyMoved{Amount: amount}
	return a.createEvent(EventMoneyWithdrawn, payload, map[string]interface{}{"command_id": commandID})
}

func (a *AccountAggregate) StartTransfer(toAccount uuid.UUID, amount int64, txID uuid.UUID, commandID string) (*EventModel, error) {
	if !a.IsOpen {
		return nil, ErrAccountNotOpen
	}
	if a.IsFrozen {
		return nil, ErrAccountFrozen
	}
	if amount <= 0 {
		return nil, ErrInvalidAmount
	}
	if a.Balance < amount {
		return nil, ErrInsufficientFunds
	}

	payload := TransferEvent{
		TransactionID: txID,
		FromAccount:   a.ID,
		ToAccount:     toAccount,
		Amount:        amount,
	}
	return a.createEvent(EventTransferStarted, payload, map[string]interface{}{"command_id": commandID})
}

func (a *AccountAggregate) ReceiveTransfer(amount int64, txID uuid.UUID, fromAccount uuid.UUID, commandID string) (*EventModel, error) {
	if !a.IsOpen {
		// Logic decision: should we accept transfer if account is closed? Probably not.
		// But in Saga, we might need to fail it.
		// Here we assume strict check.
		return nil, ErrAccountNotOpen
	}

	payload := TransferEvent{
		TransactionID: txID,
		FromAccount:   fromAccount,
		ToAccount:     a.ID,
		Amount:        amount,
	}
	return a.createEvent(EventTransferDeposited, payload, map[string]interface{}{"command_id": commandID})
}

func (a *AccountAggregate) FailTransfer(txID uuid.UUID, reason string, commandID string) (*EventModel, error) {
	// This event logs that a transfer aimed at this account failed (e.g. if ReceieveTransfer failed)
	// But actually, FailTransfer is usually recorded on the Sender side OR the Saga log.
	// In the user's prompt: Case Fail: Append Event TransferFailed into B's stream (or Saga).
	// Let's support it on B.

	payload := TransferFailed{
		TransactionID: txID,
		Reason:        reason,
	}
	return a.createEvent(EventTransferFailed, payload, map[string]interface{}{"command_id": commandID})
}

func (a *AccountAggregate) RefundTransfer(amount int64, txID uuid.UUID, commandID string) (*EventModel, error) {
	// Compensation for A
	if !a.IsOpen {
		// Even if closed, we might need to refund? Or manual intervention.
		// For simplicity, enforce Open.
		return nil, ErrAccountNotOpen
	}

	payload := TransferRefunded{
		TransactionID: txID,
		Amount:        amount,
	}
	return a.createEvent(EventTransferRefunded, payload, map[string]interface{}{"command_id": commandID})
}

func (a *AccountAggregate) FreezeAccount(reason string, commandID string) (*EventModel, error) {
	if a.IsFrozen {
		return nil, nil // Idempotent logic: already frozen
	}
	payload := AccountFrozenPayload{Reason: reason}
	return a.createEvent(EventAccountFrozen, payload, map[string]interface{}{"command_id": commandID})
}

func (a *AccountAggregate) UnfreezeAccount(reason string, commandID string) (*EventModel, error) {
	if !a.IsFrozen {
		return nil, nil // Idempotent
	}
	payload := AccountUnfrozenPayload{Reason: reason}
	return a.createEvent(EventAccountUnfrozen, payload, map[string]interface{}{"command_id": commandID})
}

// --- APPLY (STATE MUTATION) ---

func (a *AccountAggregate) Apply(events []EventModel) error {
	for _, e := range events {
		switch e.Type {
		case EventAccountOpened:
			a.IsOpen = true

		case EventMoneyDeposited, EventTransferRefunded, EventTransferDeposited:
			// Try Unmarshal based on type
			// Try Unmarshal as MoneyMoved first (common subset)
			// But TransferEvent has 'Amount' too.
			// Ideally we use specific structs.

			if e.Type == EventTransferDeposited {
				var t TransferEvent
				if err := json.Unmarshal(e.Payload, &t); err == nil {
					a.Balance += t.Amount
				}
			} else if e.Type == EventTransferRefunded {
				var t TransferRefunded
				if err := json.Unmarshal(e.Payload, &t); err == nil {
					a.Balance += t.Amount
				}
			} else {
				// MoneyDeposited
				var p MoneyMoved
				if err := json.Unmarshal(e.Payload, &p); err == nil {
					a.Balance += p.Amount
				}
			}

		case EventMoneyWithdrawn:
			var p MoneyMoved
			json.Unmarshal(e.Payload, &p)
			a.Balance -= p.Amount

		case EventTransferStarted:
			var p TransferEvent
			json.Unmarshal(e.Payload, &p)
			a.Balance -= p.Amount
		}

		// Update version
		if e.Sequence > a.Version {
			a.Version = e.Sequence
		}
	}
	return nil
}
