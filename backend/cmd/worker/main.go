package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zhangxiuzi/crystal/backend/internal/order"
	"github.com/zhangxiuzi/crystal/backend/internal/payment"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL")); databaseURL != "" {
		pool, err := pgxpool.New(ctx, databaseURL)
		if err != nil {
			log.Fatal(err)
		}
		defer pool.Close()
		if err := pool.Ping(ctx); err != nil {
			log.Fatal(err)
		}
		if err := runSQLMaintenanceLoops(ctx, pool, time.Minute); err != nil && ctx.Err() == nil {
			log.Fatal(err)
		}
		return
	}

	service := order.NewExpiryService(time.Now)
	worker := order.NewExpiryWorker(service, time.Minute)
	if err := worker.Run(ctx); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}

func runSQLMaintenanceLoops(ctx context.Context, pool *pgxpool.Pool, interval time.Duration) error {
	errs := make(chan error, 2)
	go func() {
		errs <- order.RunSQLExpiryLoop(ctx, pool, interval)
	}()
	go func() {
		// Real refund provider is intentionally nil until payment credentials are available.
		errs <- payment.RunSQLRefundReconciliationLoop(ctx, pool, interval, nil)
	}()
	err := <-errs
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
