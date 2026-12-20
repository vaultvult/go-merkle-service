# Design Notes

## Concurrency model

### Tree construction (`internal/merkle`)
- Leaves are copied defensively so callers cannot mutate internal state.
- For small levels (< 64 output nodes), hashing runs sequentially to avoid goroutine overhead.
- For larger levels, a bounded set of `runtime.GOMAXPROCS(0)` workers pulls output indices from a buffered channel and writes into preallocated slices. No mutex is needed because each output slot has a single writer.

### Worker pool (`internal/worker`)
- `Run[T, R]` launches a fixed number of goroutines (`p.workers`).
- Jobs are fed through a buffered index channel; results are stored by original index so ordering is deterministic regardless of completion order.
- Context cancellation is checked before each job; after workers finish, the context error is surfaced to the caller.
- Per-job errors are isolated in `Result.Err` so one bad item does not abort the batch.

## Graceful shutdown

`cmd/server/main.go` listens for `SIGINT`/`SIGTERM` and calls `http.Server.Shutdown` with a 10-second timeout, allowing in-flight requests to complete before exit.

## HTTP hardening

- `ReadTimeout`, `WriteTimeout`, `IdleTimeout` are configured on `http.Server`.
- Request bodies are limited with `http.MaxBytesReader` (1 MiB default).
- `json.Decoder.DisallowUnknownFields()` rejects unexpected fields.
- Middleware recovers from panics, logs structured request metadata, and returns a clean 500 JSON error.

## Scaling considerations

- For very large leaf sets (> millions), streaming leaf ingestion and disk-backed intermediate levels would reduce memory pressure.
- The worker pool could be combined with a queue (e.g., NATS/SQS) for asynchronous batch jobs.
- Proof verification is stateless and trivially horizontally scalable.
