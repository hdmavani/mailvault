# Mail Service Backend

Go backend for the Cloudflare-based mail service.

## Quick Start

### Build
```bash
go build -o bin/maild ./cmd/maild
```

### Run
```bash
./bin/maild
```

### Configuration

Copy the example config and customize:
```bash
cp configs/maild.example.yaml configs/maild.yaml
# Edit configs/maild.yaml with your settings
```

### Test
```bash
go test ./...
```

## Project Structure

```
backend/
├── cmd/maild/          # Binary entrypoint
├── internal/           # Private application code
│   ├── config/         # Configuration loading
│   ├── http/           # HTTP server infrastructure
│   ├── inbound/        # Email ingestion
│   ├── mailstore/      # Email storage
│   ├── parser/         # Email parsing
│   ├── domain/         # Domain management
│   ├── email/          # Email entities
│   ├── outbound/       # Outbound email
│   ├── security/       # HMAC & validation
│   └── db/             # Database
├── pkg/                # Reusable utilities
├── configs/            # Configuration files
├── go.mod
└── go.sum
```

## Development

See the main project [README.md](../README.md) and [CLAUDE.md](../CLAUDE.md) for comprehensive development guidelines.
