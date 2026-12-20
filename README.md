# go-merkle-service

A concurrent Merkle tree service in Go for blockchain state validation.

Built to demonstrate production-grade Go engineering: bounded concurrency, context cancellation, graceful shutdown, structured logging, table-driven tests, race-detector-clean test suite, benchmarks, Docker, and CI.

## Features

- **Concurrent Merkle tree construction** — SHA-256 leaf hashing, `left || right` internal nodes, odd-node duplication, bounded worker parallelism for large levels.
- **Inclusion proofs & verification** — generate sibling paths from any leaf index and verify against a root.
- **Bounded worker pool** — generic, context-aware batch execution with ordered results and isolated errors.
- **HTTP API** — `GET /healthz`, `GET /readyz`, `POST /v1/root`, `POST /v1/proof`, `POST /v1/verify`, `POST /v1/batch-root`.
- **Production hardening** — server read/write/idle timeouts, request body size limits, panic recovery middleware, structured JSON logging (`log/slog`), graceful shutdown on `SIGINT`/`SIGTERM`.

## Architecture

```text
cmd/server           -> entrypoint, config, signal handling, graceful shutdown
internal/merkle      -> concurrent tree construction, proof generation, verification
internal/worker      -> bounded worker pool + batch Merkle root helper
internal/api         -> HTTP handlers, middleware, JSON encoding/decoding
internal/config      -> environment-based configuration

> Earlier standalone verifier: [go-merkle-verifier](https://github.com/vaultvult/go-merkle-verifier)

> Earlier standalone verifier: [go-merkle-verifier](https://github.com/vaultvult/go-merkle-verifier)
