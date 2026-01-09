# Event-Driven Core Banking System

```
event-driven-core-banking/
├── cmd/                          # Application entrypoints
│   ├── server/                   # API server
│   └── workers/                  # Background workers
│
├── internal/                     # Private application code
│   ├── api/                      # HTTP/GraphQL handlers
│   ├── application/              # Use cases & orchestration
│   ├── domain/                   # Business logic (pure)
│   ├── infrastructure/           # External dependencies
│   │   ├── firestore/           # Firestore implementation
│   │   └── monitoring/          # Prometheus metrics
│   └── config/                   # Configuration management
│
├── deployments/                  # Deployment configurations
│   ├── docker-compose.yml       # Local development
│   ├── Dockerfile.server        # Server container
│   ├── Dockerfile.workers       # Workers container
│   └── Dockerfile.emulator      # Firestore emulator
│
├── config/                       # Configuration files
│   ├── firebase.json            # Firebase emulator config
│   ├── .env.local.template      # Local environment template
│   └── .env.prod.template       # Production environment template
│
├── scripts/                      # Utility scripts
│   ├── verify_system.sh         # System verification
│   ├── test_fraud.sh            # Fraud detection test
│   ├── test_silence.sh          # Silence rule test
│   ├── load_test.sh             # Load testing
│   ├── run_all_tests.sh         # Run all tests
│   └── switch_env.sh            # Environment switcher
│
├── docs/                         # Documentation
│   ├── README.md                # Documentation index
│   ├── QUICK_START.md           # Quick start guide
│   ├── ARCHITECTURE_OVERVIEW.md # Architecture details
│   ├── DOMAIN_LAYER.md          # Domain logic walkthrough
│   ├── APPLICATION_LAYER.md     # Application layer details
│   ├── INFRASTRUCTURE_LAYER.md  # Infrastructure details
│   ├── ENVIRONMENT_GUIDE.md     # Environment management
│   ├── PRODUCTION_SETUP.md      # Production setup guide
│   ├── PRODUCTION_STATUS.md     # Production status
│   └── DOCUMENTATION_SUMMARY.md # Documentation summary
│
├── firebase-data/                # Firestore emulator data (gitignored)
│
├── .gitignore                    # Git ignore rules
├── go.mod                        # Go module definition
├── go.sum                        # Go dependencies
├── README.md                     # Project README
├── docker-compose.yml            # Symlink to deployments/
└── firebase.json                 # Symlink to config/

# Gitignored files:
├── .env                          # Active environment config
├── .env.json                     # Service account credentials
```

## Directory Purposes

### `/cmd`
Application entry points. Each subdirectory is a separate binary.
- `server/`: REST API + GraphQL server
- `workers/`: Background processing (Saga, Projection, Fraud)

### `/internal`
Private application code (cannot be imported by external projects).
- `api/`: HTTP handlers, GraphQL resolvers
- `application/`: Business use cases, orchestration
- `domain/`: Pure business logic (no dependencies)
- `infrastructure/`: Database, monitoring, external services
- `config/`: Configuration loading and validation

### `/deployments`
Deployment configurations and Dockerfiles.
- All Docker-related files
- docker-compose for local development
- Production deployment configs (future: k8s)

### `/config`
Configuration templates and files.
- Environment templates
- Firebase/Firestore configuration
- Not sensitive data (templates only)

### `/scripts`
Utility scripts for development and testing.
- Testing scripts
- Environment management
- Development helpers

### `/docs`
Comprehensive documentation.
- Architecture guides
- Code walkthroughs
- Setup instructions
- Operational guides

## Design Principles

### Clean Architecture
```
Domain (center) → Application → Infrastructure → API
```
- Domain has NO dependencies
- Application depends on Domain
- Infrastructure implements interfaces
- API is the outermost layer

### Dependency Rule
Dependencies point inward:
- API → Application → Domain
- Infrastructure → Application (via interfaces)
- Domain knows nothing about outer layers

### Separation of Concerns
- **Domain**: Business rules only
- **Application**: Orchestration & use cases
- **Infrastructure**: Technical implementation
- **API**: HTTP/GraphQL interface

## File Naming Conventions

### Go Files
- `snake_case.go` for regular files
- `*_test.go` for tests
- One main type per file (e.g., `account_service.go`)

### Scripts
- `snake_case.sh` for shell scripts
- Executable permissions set
- Shebang line included

### Documentation
- `SCREAMING_SNAKE_CASE.md` for guides
- `README.md` for indexes
- Markdown format

## Symlinks

Root-level symlinks for convenience:
- `docker-compose.yml` → `deployments/docker-compose.yml`
- `firebase.json` → `config/firebase.json`

This allows running `docker compose up` from root while keeping files organized.

## Ignored Directories

- `firebase-data/`: Emulator persistence
- Binary files: `server`, `workers`
- Generated files: `generated.go`, `resolver.go`
- Environment files: `.env`, `.env.json`

## Best Practices

1. **Keep root clean**: Only essential files in root
2. **Group by function**: Related files in same directory
3. **Clear naming**: Directory names explain purpose
4. **Documentation nearby**: Docs in `/docs`, not scattered
5. **Scripts separate**: All scripts in `/scripts`
6. **Config centralized**: All config in `/config`
