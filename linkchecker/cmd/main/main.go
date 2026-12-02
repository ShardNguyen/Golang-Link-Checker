// Command checker checks a list of URLs concurrently.
//
//	go run ./cmd/main/ -workers 5 -timeout 5s https://go.dev https://example.com
//
// This file is already complete. It just calls your CheckAll.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	checker "linkchecker/pkg/checker"
)

func main() {
	workers := flag.Int("workers", 4, "number of concurrent requests")
	timeout := flag.Duration("timeout", 10*time.Second, "overall deadline for all checks")
	flag.Parse()

	urls := flag.Args()
	if len(urls) == 0 {
		fmt.Fprintln(os.Stderr, "usage: checker [-workers N] [-timeout 10s] URL...")
		os.Exit(2)
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	results := checker.CheckAll(ctx, urls, *workers)

	failed := 0
	for _, r := range results {
		switch {
		case r.Err != nil:
			failed++
			fmt.Printf("ERROR  %-40s %v\n", r.URL, r.Err)
		case r.Status >= 400:
			failed++
			fmt.Printf("%-6d %-40s (%v)\n", r.Status, r.URL, r.Duration.Round(time.Millisecond))
		default:
			fmt.Printf("%-6d %-40s (%v)\n", r.Status, r.URL, r.Duration.Round(time.Millisecond))
		}
	}

	fmt.Printf("\n%d checked, %d problems\n", len(results), failed)
	if failed > 0 {
		os.Exit(1)
	}
}
