// Exercise 7: Mini project - a concurrent link checker.
//
// This combines everything: goroutines, channels, a worker pool, and context.
// When CheckAll works, try the real command-line tool:
//
//	go run ./cmd/main/ -workers 5 https://go.dev https://example.com
package checker

import (
	"context"
	"net/http"
	"sync"
	"time"
)

// Result describes the outcome of checking one URL.
type Result struct {
	URL      string        // the URL that was checked
	Status   int           // HTTP status code (0 if the request failed)
	Err      error         // non-nil if the request could not be completed
	Duration time.Duration // how long the request took
}

// CheckAll performs an HTTP GET for every URL using `workers` goroutines and
// returns one Result per URL, IN THE SAME ORDER as urls.
//
// Rules:
//   - At most `workers` requests in flight at once (workers < 1 means 1).
//   - A 404 or 500 is NOT an error: set Status and leave Err nil. Err is only
//     for failures like "connection refused", an invalid URL, or a cancelled
//     context.
//   - Requests must respect ctx. Create them with
//     http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
//     so cancelling ctx (or a timeout) aborts requests that are in progress.
//   - Always close the response body (defer resp.Body.Close()).
//
// This is exercise 5 (worker pool) with real work inside. If you finished
// that one, the structure is identical.

func Worker(id int, ctx context.Context, urlIdxCh <-chan int, urls *[]string, results *[]Result) {
	// Get the next URL index from the channel and process it
	for urlIdx := range urlIdxCh {
		url := (*urls)[urlIdx]

		// Create a new HTTP request with the provided context
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)

		if err != nil {
			(*results)[urlIdx] = Result{URL: url, Err: err}
			continue
		}

		// Perform the HTTP request and get the response
		start := time.Now()
		resp, err := http.DefaultClient.Do(req)
		duration := time.Since(start)

		if err != nil {
			(*results)[urlIdx] = Result{URL: url, Err: err, Duration: duration}
			continue
		}

		// Close the response body
		defer resp.Body.Close()

		// Update the result with the HTTP status and duration
		(*results)[urlIdx] = Result{URL: url, Status: resp.StatusCode, Duration: duration}
	}
}

func CheckAll(ctx context.Context, urls []string, workers int) []Result {
	// TODO
	if workers < 1 {
		workers = 1
	}

	urlIdxCh := make(chan int, 1)        // Create a channel to send URLs to workers
	results := make([]Result, len(urls)) // Create a slice to store results
	wg := sync.WaitGroup{}               // WaitGroup to wait for all workers to finish

	// Start worker goroutines
	for i := 0; i < workers; i++ {
		wg.Go(func() {
			Worker(i, ctx, urlIdxCh, &urls, &results)
		})
	}

	// Send URLs to the urlCh channel
	go func() {
		for i := range urls {
			// Use select to check if the context is done before sending the URL index
			select {
			case <-ctx.Done():
				close(urlIdxCh) // Close the channel if context is done
				return
			case urlIdxCh <- i:
				// Check if the context is done after sending the URL index
				select {
				case <-ctx.Done():
					close(urlIdxCh)
					return
				default:
					continue
				}
			}
		}
		close(urlIdxCh) // Close the channel after sending all URLs
	}()

	wg.Wait() // Wait for all workers to finish

	return results
}
