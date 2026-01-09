# Contributing to Event-Driven Core Banking

Thank you for your interest in contributing! This document provides guidelines and best practices.

## 📋 Table of Contents

- [Code of Conduct](#code-of-conduct)
- [Getting Started](#getting-started)
- [Project Structure](#project-structure)
- [Development Workflow](#development-workflow)
- [Coding Standards](#coding-standards)
- [Testing](#testing)
- [Documentation](#documentation)
- [Pull Request Process](#pull-request-process)

---

## Code of Conduct

- Be respectful and inclusive
- Focus on constructive feedback
- Help others learn and grow

---

## Getting Started

### Prerequisites

- Go 1.23+
- Docker & Docker Compose
- Git

### Setup Development Environment

```bash
# Clone repository
git clone https://github.com/khoahotran/event-driven-core-banking.git
cd event-driven-core-banking

# Start services
docker compose up -d

# Run tests
./scripts/run_all_tests.sh
```

---

## Project Structure

See [PROJECT_STRUCTURE.md](PROJECT_STRUCTURE.md) for detailed structure.

**Key Directories:**
- `/cmd`: Application entrypoints
- `/internal`: Private application code
- `/deployments`: Docker configurations
- `/scripts`: Development scripts
- `/docs`: Documentation

---

## Development Workflow

### 1. Create a Branch

```bash
git checkout -b feature/your-feature-name
```

### 2. Make Changes

Follow the [Coding Standards](#coding-standards) below.

### 3. Test Your Changes

```bash
# Run all tests
./scripts/run_all_tests.sh

# Run specific tests
./scripts/verify_system.sh
./scripts/test_fraud.sh

# Build
go build ./...
```

### 4. Commit

```bash
git add .
git commit -m "feat: add new feature"
```

**Commit Message Format:**
```
<type>: <description>

[optional body]

[optional footer]
```

**Types:**
- `feat`: New feature
- `fix`: Bug fix
- `docs`: Documentation
- `refactor`: Code refactoring
- `test`: Adding tests
- `chore`: Maintenance

### 5. Push and Create PR

```bash
git push origin feature/your-feature-name
```

Then create a Pull Request on GitHub.

---

## Coding Standards

### Go Code Style

Follow [Effective Go](https://golang.org/doc/effective_go.html) and these additional rules:

#### 1. **Clean Architecture Layers**

```go
// ✅ GOOD: Domain has no dependencies
package domain

type AccountAggregate struct {
    ID      uuid.UUID
    Balance int64
}

// ❌ BAD: Domain depends on infrastructure
package domain

import "cloud.google.com/go/firestore"  // NO!
```

#### 2. **Naming Conventions**

```go
// Files: snake_case.go
account_service.go
event_store.go

// Types: PascalCase
type AccountService struct {}
type EventStore struct {}

// Functions: camelCase (exported: PascalCase)
func (s *AccountService) OpenAccount() {}  // Exported
func (s *AccountService) loadAggregate() {} // Private
```

#### 3. **Error Handling**

```go
// ✅ GOOD: Wrap errors with context
if err != nil {
    return fmt.Errorf("failed to load aggregate: %w", err)
}

// ❌ BAD: Lose error context
if err != nil {
    return err
}
```

#### 4. **Comments**

```go
// ✅ GOOD: Explain WHY, not WHAT
// Use int64 for balance to avoid floating point errors
// Example: 0.1 + 0.2 = 0.30000000000000004 in float64
type Account struct {
    Balance int64
}

// ❌ BAD: State the obvious
// Balance is the account balance
type Account struct {
    Balance int64
}
```

### File Organization

```
internal/domain/
├── account-aggregate.go  # Main aggregate
├── events.go            # Event definitions
└── errors.go            # Domain errors

internal/application/
├── account_service.go    # Command handlers
├── saga_manager.go       # Saga orchestration
└── *_worker.go          # Background workers
```

---

## Testing

### Unit Tests

```go
// File: account_service_test.go
func TestAccountService_OpenAccount(t *testing.T) {
    // Arrange
    mockStore := &MockEventStore{}
    service := NewAccountService(mockStore, nil)
    
    // Act
    err := service.OpenAccount(ctx, id, "Alice", "cmd-001")
    
    // Assert
    assert.NoError(t, err)
    assert.Equal(t, 1, mockStore.AppendCallCount)
}
```

### Integration Tests

```bash
# Run system verification
./scripts/verify_system.sh

# Run fraud detection tests
./scripts/test_fraud.sh
./scripts/test_silence.sh
```

### Test Coverage

```bash
go test -cover ./...
```

---

## Documentation

### Code Documentation

```go
// OpenAccount creates a new account for the specified owner.
// It returns an error if the account is already open.
//
// Example:
//   err := svc.OpenAccount(ctx, id, "Alice", "cmd-001")
func (s *AccountService) OpenAccount(...) error {
    // ...
}
```

### Markdown Documentation

- Update relevant docs in `/docs`
- Follow existing format
- Include code examples
- Add diagrams if helpful

---

## Pull Request Process

### 1. Checklist

Before submitting a PR, ensure:

- [ ] Code follows style guidelines
- [ ] All tests pass
- [ ] New tests added for new features
- [ ] Documentation updated
- [ ] No merge conflicts
- [ ] Commit messages follow convention

### 2. PR Description Template

```markdown
## Description
Brief description of changes

## Type of Change
- [ ] Bug fix
- [ ] New feature
- [ ] Breaking change
- [ ] Documentation update

## Testing
How was this tested?

## Checklist
- [ ] Tests pass
- [ ] Documentation updated
- [ ] Code reviewed
```

### 3. Review Process

1. Automated checks run (tests, linting)
2. Code review by maintainers
3. Address feedback
4. Approval and merge

---

## Architecture Guidelines

### Domain Layer

- **Pure business logic**
- No infrastructure dependencies
- Immutable events
- Clear business rules

### Application Layer

- Orchestrate domain logic
- Handle transactions
- Implement use cases
- No business logic

### Infrastructure Layer

- Implement interfaces
- Database operations
- External services
- No business logic

### API Layer

- HTTP/GraphQL handlers
- Request validation
- Error mapping
- No business logic

---

## Common Tasks

### Adding a New Command

1. **Domain**: Add method to aggregate
```go
// internal/domain/account-aggregate.go
func (a *AccountAggregate) NewCommand(...) (*EventModel, error) {
    // Validate
    // Create event
    return event, nil
}
```

2. **Application**: Add service method
```go
// internal/application/account_service.go
func (s *AccountService) NewCommand(...) error {
    return s.executeCommand(ctx, id, cmdID, func(agg *domain.AccountAggregate) (*domain.EventModel, error) {
        return agg.NewCommand(...)
    })
}
```

3. **API**: Add endpoint
```go
// internal/api/handlers.go
func (r *Router) newCommand(c *gin.Context) {
    // Parse request
    // Call service
    // Return response
}
```

4. **Test**: Add tests
```bash
./scripts/verify_system.sh
```

### Adding a New Worker

1. Create worker file in `internal/application/`
2. Implement worker interface
3. Register in `cmd/workers/main.go`
4. Add tests

---

## Questions?

- Read the [documentation](docs/README.md)
- Check existing issues
- Ask in discussions

---

**Thank you for contributing! 🎉**
