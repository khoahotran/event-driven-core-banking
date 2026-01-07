package domain_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/khoahotran/event-driven-core-banking/internal/domain"
	"github.com/stretchr/testify/assert"
)

func TestAccountAggregate_Apply(t *testing.T) {
	id := uuid.New()
	agg := domain.NewAccountAggregate(id)

	// 1. Open Account
	openPayload, _ := json.Marshal(domain.AccountOpened{Owner: "John Doe"})
	events := []domain.EventModel{
		{
			AggregateID: id,
			Sequence:    1,
			Type:        domain.EventAccountOpened,
			Payload:     openPayload,
			CreatedAt:   time.Now(),
		},
	}

	err := agg.Apply(events)
	assert.NoError(t, err)
	assert.True(t, agg.IsOpen)
	assert.Equal(t, int64(0), agg.Balance)
	assert.Equal(t, uint64(1), agg.Version)

	// 2. Deposit
	depositPayload, _ := json.Marshal(domain.MoneyMoved{Amount: 100})
	events = append(events, domain.EventModel{
		AggregateID: id,
		Sequence:    2,
		Type:        domain.EventMoneyDeposited,
		Payload:     depositPayload,
		CreatedAt:   time.Now(),
	})

	err = agg.Apply(events[1:]) // Apply new event
	assert.NoError(t, err)
	assert.Equal(t, int64(100), agg.Balance)
	assert.Equal(t, uint64(2), agg.Version)

	// 3. Withdraw
	withdrawPayload, _ := json.Marshal(domain.MoneyMoved{Amount: 40})
	events = append(events, domain.EventModel{
		AggregateID: id,
		Sequence:    3,
		Type:        domain.EventMoneyWithdrawn,
		Payload:     withdrawPayload,
		CreatedAt:   time.Now(),
	})

	err = agg.Apply(events[2:])
	assert.NoError(t, err)
	assert.Equal(t, int64(60), agg.Balance)

	// 4. Transform: Full Replay
	newAgg := domain.NewAccountAggregate(id)
	err = newAgg.Apply(events)
	assert.NoError(t, err)
	assert.Equal(t, int64(60), newAgg.Balance)
	assert.True(t, newAgg.IsOpen)
	assert.Equal(t, uint64(3), newAgg.Version)
}

func TestAccountAggregate_Commands(t *testing.T) {
	id := uuid.New()
	agg := domain.NewAccountAggregate(id)
	cmdID := "cmd-1"

	// Open
	event, err := agg.OpenAccount("Alice", cmdID)
	assert.NoError(t, err)
	assert.NotNil(t, event)
	assert.Equal(t, domain.EventAccountOpened, event.Type)

	// Apply it
	agg.Apply([]domain.EventModel{*event})
	assert.True(t, agg.IsOpen)

	// Deposit
	event, err = agg.Deposit(500, "cmd-2")
	assert.NoError(t, err)
	assert.Equal(t, domain.EventMoneyDeposited, event.Type)
	agg.Apply([]domain.EventModel{*event})
	assert.Equal(t, int64(500), agg.Balance)

	// Fail Withdraw
	_, err = agg.Withdraw(600, "cmd-3") // 600 > 500
	assert.ErrorIs(t, err, domain.ErrInsufficientFunds)
}
