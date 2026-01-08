package graphql

import (
	"github.com/khoahotran/event-driven-core-banking/internal/application"
	"github.com/khoahotran/event-driven-core-banking/internal/infrastructure/firestore"
)

// This file will not be regenerated automatically.
//
// It serves as dependency injection for your app, add any dependencies you require here.

type Resolver struct {
	AccountService *application.AccountService
	ProjectionRepo *firestore.ProjectionRepository
}
