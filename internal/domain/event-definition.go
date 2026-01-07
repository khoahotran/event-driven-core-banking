package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type EventType string

const (
	EventAccountOpened     EventType = "AccountOpened"
	EventMoneyDeposited    EventType = "MoneyDeposited"
	EventMoneyWithdrawn    EventType = "MoneyWithdrawn"
	EventTransferStarted   EventType = "TransferStarted"   // Debit A
	EventTransferDeposited EventType = "TransferDeposited" // Credit B
	EventTransferFailed    EventType = "TransferFailed"    // Trigger Rollback
	EventTransferRefunded  EventType = "TransferRefunded"  // Compensate A
	EventFraudDetected     EventType = "FraudDetected"     // Fraud Engine Output
	EventAccountFrozen     EventType = "AccountFrozen"     // Command Result
	EventAccountUnfrozen   EventType = "AccountUnfrozen"   // Admin Action
)

// EventModel là cấu trúc lưu xuống DB
type EventModel struct {
	ID          int64           `db:"id"`
	AggregateID uuid.UUID       `db:"aggregate_id"`
	Sequence    uint64          `db:"sequence"` // Version
	Type        EventType       `db:"event_type"`
	Payload     json.RawMessage `db:"payload"`
	Metadata    json.RawMessage `db:"metadata"` // Chứa CommandID, Timestamp
	CreatedAt   time.Time       `db:"created_at"`
}

// Payload structs (Strongly typed)
type AccountOpened struct {
	Owner string `json:"owner"`
}

type MoneyMoved struct {
	Amount int64 `json:"amount"` // Positive for deposit, negative logic handles withdrawal
}

type TransferEvent struct {
	TransactionID uuid.UUID `json:"tx_id"`
	FromAccount   uuid.UUID `json:"from"`
	ToAccount     uuid.UUID `json:"to"`
	Amount        int64     `json:"amount"`
}

type TransferFailed struct {
	TransactionID uuid.UUID `json:"tx_id"`
	Reason        string    `json:"reason"`
}

type TransferRefunded struct {
	TransactionID uuid.UUID `json:"tx_id"`
	Amount        int64     `json:"amount"`
}

type FraudDetectedPayload struct {
	RuleName  string  `json:"rule_name"`
	RiskScore float64 `json:"risk_score"`
	Details   string  `json:"details"`
}

type AccountFrozenPayload struct {
	Reason string `json:"reason"`
}

type AccountUnfrozenPayload struct {
	Reason string `json:"reason"`
}
