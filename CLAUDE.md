# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

This is a single-file Go application (`source/main.go`) designed to demonstrate Kubernetes integration patterns. The application is intentionally simple and self-contained for educational/demo purposes.

## Build and Run Commands

**Build:**
```bash
cd source
go build -o k8s-demo-app main.go
```

**Run:**
```bash
cd source
go run main.go
# Or run the binary:
./k8s-demo-app
```

**Run in background (for testing):**
```bash
./k8s-demo-app &
```

The application starts on port 8080 and logs to stdout in JSON format.

## Architecture

### Single-File Design
The entire application is in `source/main.go` (~500 lines). This is intentional - it's a demo app meant to be easily understood and deployed.

### Core Components

**AppState (Thread-Safe State Management):**
- Global `appState` variable protected by `sync.RWMutex`
- Tracks: liveness/readiness fail counts, CPU load status, allocated memory, business counters
- All state mutations are synchronized to ensure thread safety

**HTTP Router (Go 1.22+ Enhanced Routing):**
- Uses `net/http.ServeMux` with method-specific routing (e.g., `POST /control/liveness/fail`)
- All routes wrapped with `loggingMiddleware` for automatic request/response logging
- Routing patterns leverage Go 1.22+ features - requires `go 1.25` in go.mod

**Prometheus Metrics:**
- Initialized globally using `promauto` (auto-registration)
- Metrics updated inline within handlers
- Custom metrics follow naming convention: `app_*` for application-specific, `http_*` for HTTP layer

**Resource Load Simulation:**
- CPU load: Spawns goroutines (one per CPU core) that perform math operations in tight loops
- Memory load: Allocates byte slice and fills it to prevent compiler optimization
- Both use background goroutines with timed cleanup

**Health Check State Machine:**
- Liveness/Readiness maintain countdown counters
- Each probe check decrements counter if > 0, returns 503
- When counter reaches 0, returns 200
- Allows simulating temporary failures for K8s probe testing

## Key Endpoints

**Control Endpoints (Testing K8s Behavior):**
- `POST /control/liveness/fail?count=N` - Next N liveness checks will fail
- `POST /control/readiness/fail?count=N` - Next N readiness checks will fail
- `POST /control/reset` - Reset all state (counters, memory, trigger GC)

**Load Generation (Testing HPA):**
- `POST /load/cpu?duration=30s` - Generate CPU load across all cores
- `POST /load/memory?mb=100&duration=30s` - Allocate memory temporarily

**Business Endpoints (Generate Metrics):**
- `POST /api/orders`, `POST /api/users`, `GET /api/products`
- Simulate realistic application traffic with variable latency
- Each increments corresponding Prometheus counter and histogram

## Prometheus Metrics Exported

**Application State:**
- `app_liveness_status` - Current liveness (0/1)
- `app_readiness_status` - Current readiness (0/1)
- `app_cpu_load_active` - CPU load generator running (0/1)
- `app_memory_allocated_bytes` - Bytes allocated by memory load

**HTTP Layer:**
- `http_requests_total{method,path,status}` - Request counter
- `http_request_duration_seconds{method,path}` - Request latency histogram

**Business Metrics:**
- `app_business_orders_total` - Total orders created
- `app_business_users_total` - Total users created
- `app_business_operation_duration_seconds{operation}` - Business operation latency

## Logging

Uses Go 1.21+ `log/slog` package with JSON handler for structured logging. All HTTP requests automatically logged via middleware with: method, path, status, duration_ms, remote_addr.

## Code Style Requirements

**Idiomatic Go:**
- Use Go 1.25 features (enhanced routing, modern stdlib)
- Standard library preferred over external dependencies
- Single dependency: `prometheus/client_golang`
- Thread safety via sync primitives (not channels for this use case)
- Graceful shutdown with context and 30s timeout

**When modifying:**
- Keep the single-file structure (main.go)
- Maintain JSON logging for all operations
- Use `sync.RWMutex` for state access
- Follow existing Prometheus metric naming conventions
- All background operations must have cleanup/timeout logic
