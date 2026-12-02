package checker

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func newServer(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var current, max atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("/ok", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/missing", func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		n := current.Add(1)
		defer current.Add(-1)
		for {
			m := max.Load()
			if n <= m || max.CompareAndSwap(m, n) {
				break
			}
		}
		select {
		case <-time.After(100 * time.Millisecond):
		case <-r.Context().Done():
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/hang", func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(5 * time.Second):
		case <-r.Context().Done():
		}
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &max
}

func TestStatusesInOrder(t *testing.T) {
	srv, _ := newServer(t)
	urls := []string{srv.URL + "/ok", srv.URL + "/missing", srv.URL + "/ok"}

	got := CheckAll(context.Background(), urls, 2)
	if len(got) != len(urls) {
		t.Fatalf("got %d results, want %d", len(got), len(urls))
	}
	wantStatus := []int{200, 404, 200}
	for i, r := range got {
		if r.URL != urls[i] {
			t.Errorf("results[%d].URL = %q, want %q (results must keep the input order)", i, r.URL, urls[i])
		}
		if r.Err != nil {
			t.Errorf("results[%d].Err = %v, want nil (a 404 is not an error)", i, r.Err)
		}
		if r.Status != wantStatus[i] {
			t.Errorf("results[%d].Status = %d, want %d", i, r.Status, wantStatus[i])
		}
	}
}

func TestDurationRecorded(t *testing.T) {
	srv, _ := newServer(t)
	got := CheckAll(context.Background(), []string{srv.URL + "/slow"}, 1)
	if len(got) != 1 {
		t.Fatalf("got %d results, want 1", len(got))
	}
	if got[0].Duration < 90*time.Millisecond {
		t.Errorf("Duration = %v, want at least ~100ms for the slow endpoint", got[0].Duration)
	}
}

func TestConnectionErrorIsReported(t *testing.T) {
	// Nothing listens on port 1, so the connection is refused.
	got := CheckAll(context.Background(), []string{"http://127.0.0.1:1/"}, 1)
	if len(got) != 1 {
		t.Fatalf("got %d results, want 1", len(got))
	}
	if got[0].Err == nil {
		t.Error("expected Err to be set for an unreachable server")
	}
	if got[0].Status != 0 {
		t.Errorf("Status = %d, want 0 when the request failed", got[0].Status)
	}
}

func TestRunsConcurrently(t *testing.T) {
	srv, _ := newServer(t)
	urls := make([]string, 10)
	for i := range urls {
		urls[i] = srv.URL + "/slow"
	}

	start := time.Now()
	got := CheckAll(context.Background(), urls, 10)
	elapsed := time.Since(start)

	if len(got) != 10 {
		t.Fatalf("got %d results, want 10", len(got))
	}
	// Sequentially this would take ~1s.
	if elapsed > 600*time.Millisecond {
		t.Errorf("took %v; 10 requests with 10 workers should take ~100ms", elapsed)
	}
}

func TestRespectsWorkerLimit(t *testing.T) {
	srv, max := newServer(t)
	urls := make([]string, 8)
	for i := range urls {
		urls[i] = srv.URL + "/slow"
	}

	got := CheckAll(context.Background(), urls, 2)
	if len(got) != 8 {
		t.Fatalf("got %d results, want 8", len(got))
	}
	if m := max.Load(); m > 2 {
		t.Errorf("server saw %d simultaneous requests, but only 2 workers are allowed", m)
	}
	if m := max.Load(); m < 2 {
		t.Errorf("server never saw 2 simultaneous requests; the work should run concurrently")
	}
}

func TestContextCancellation(t *testing.T) {
	srv, _ := newServer(t)
	urls := []string{srv.URL + "/hang", srv.URL + "/hang", srv.URL + "/hang"}

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	got := CheckAll(ctx, urls, 3)
	elapsed := time.Since(start)

	if elapsed > 2*time.Second {
		t.Fatalf("took %v; requests should be aborted when ctx times out", elapsed)
	}
	if len(got) != 3 {
		t.Fatalf("got %d results, want 3", len(got))
	}
	for i, r := range got {
		if !errors.Is(r.Err, context.DeadlineExceeded) {
			t.Errorf("results[%d].Err = %v, want context.DeadlineExceeded", i, r.Err)
		}
	}
}

func TestNoURLs(t *testing.T) {
	done := make(chan []Result, 1)
	go func() { done <- CheckAll(context.Background(), nil, 3) }()
	select {
	case got := <-done:
		if len(got) != 0 {
			t.Fatalf("got %v, want empty", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("CheckAll hung on empty input")
	}
}
