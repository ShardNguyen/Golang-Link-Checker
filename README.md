# linkchecker

A small concurrent link checker written in Go. Give it a list of URLs and it checks them in parallel using a worker pool, then reports the HTTP status and response time for each one.

> **About this project:** this is a mini project I built to learn Go. It is the final exercise in a series of Go exercises created by Claude. Claude wrote `cmd/main/main.go` and `pkg/checker/checker_test.go`. I wrote the implementation in `pkg/checker/checker.go`.

## What it practices

- Goroutines and `sync.WaitGroup`
- Channels and the worker-pool pattern
- `context.Context` for timeouts and cancellation
- Making HTTP requests with `net/http`
- Testing with `httptest`

## Project structure

```
linkchecker/
├── go.mod
├── cmd/
│   └── main/
│       └── main.go            # CLI entry point (provided by Claude)
└── pkg/
    └── checker/
        ├── checker.go         # CheckAll and Worker (my implementation)
        └── checker_test.go    # Test suite (provided by Claude)
```

## Requirements

- Go 1.27, as declared in `go.mod`. The code uses `sync.WaitGroup.Go`, which needs Go 1.25 or newer.

## Usage

Run it from the project root:

```bash
go run ./cmd/main/ -workers 5 -timeout 5s https://go.dev https://example.com
```

### Flags

| Flag       | Default | Description                                   |
|------------|---------|-----------------------------------------------|
| `-workers` | `4`     | Number of concurrent requests                 |
| `-timeout` | `10s`   | Overall deadline for all checks combined      |

### Example output

The output below is illustrative. Your status codes and timings will differ.

```
200    https://go.dev                           (112ms)
200    https://example.com                      (87ms)
404    https://example.com/nope                 (95ms)
ERROR  http://127.0.0.1:1/                      Get "http://127.0.0.1:1/": dial tcp 127.0.0.1:1: connect: connection refused

4 checked, 2 problems
```

A URL counts as a problem if the request failed (`ERROR`) or the server returned a status of 400 or higher. The program exits with code `1` if there are any problems and `0` if everything is fine. It exits with `2` if no URLs are given.

## How it works

`CheckAll(ctx, urls, workers)` in `pkg/checker/checker.go`:

1. Clamps `workers` to at least 1.
2. Starts `workers` goroutines. Each one reads URL indexes from a channel and fetches that URL with `http.NewRequestWithContext`, so requests are cancelled when the context expires.
3. Runs a separate goroutine that feeds the URL indexes into the channel. It stops early if the context is cancelled.
4. Writes each result into the slot of a pre-sized slice at the URL's own index. This keeps results in the same order as the input and avoids needing a mutex, because each worker writes to a different element.
5. Waits for all workers with a `WaitGroup` and returns the results.

Each `Result` contains:

| Field      | Meaning                                              |
|------------|------------------------------------------------------|
| `URL`      | The URL that was checked                             |
| `Status`   | HTTP status code (`0` if the request failed)         |
| `Err`      | Set only if the request could not be completed       |
| `Duration` | How long the request took                            |

A 404 or 500 response is **not** treated as an error. `Status` is set and `Err` stays `nil`. `Err` is only for failures such as a refused connection, an invalid URL, or a cancelled context.