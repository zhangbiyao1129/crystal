package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestMaintenanceLoopsShareContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan string, 3)
	loop := func(name string) maintenanceLoop {
		return func(ctx context.Context) error {
			started <- name
			<-ctx.Done()
			return ctx.Err()
		}
	}
	done := make(chan error, 1)
	go func() {
		done <- runMaintenanceLoops(ctx, loop("expiry"), loop("refund"), loop("notification"))
	}()

	seen := map[string]bool{}
	for len(seen) < 3 {
		select {
		case name := <-started:
			seen[name] = true
		case <-time.After(time.Second):
			t.Fatalf("started loops = %v, want all maintenance loops", seen)
		}
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("runMaintenanceLoops() error = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("maintenance loops did not stop after context cancellation")
	}
}
