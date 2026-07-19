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
	"github.com/zhangxiuzi/crystal/backend/internal/notification"
	"github.com/zhangxiuzi/crystal/backend/internal/order"
	"github.com/zhangxiuzi/crystal/backend/internal/payment"
)

type maintenanceLoop func(context.Context) error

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
		if err := runSQLMaintenanceLoops(ctx, pool, time.Minute, nil); err != nil && ctx.Err() == nil {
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

func runSQLMaintenanceLoops(
	ctx context.Context,
	pool *pgxpool.Pool,
	interval time.Duration,
	notificationHandler notification.JobHandler,
) error {
	loops := []maintenanceLoop{
		func(ctx context.Context) error {
			return order.RunSQLExpiryLoop(ctx, pool, interval)
		},
		func(ctx context.Context) error {
			// Real refund provider is intentionally nil until payment credentials are available.
			return payment.RunSQLRefundReconciliationLoop(ctx, pool, interval, nil)
		},
	}
	if notificationHandler != nil {
		worker := notification.NewWorker(notification.NewSQLStore(pool), notificationHandler, notification.WorkerOptions{
			Interval: interval,
		})
		loops = append(loops, worker.Run)
	}
	return runMaintenanceLoops(ctx, loops...)
}

func runMaintenanceLoops(ctx context.Context, loops ...maintenanceLoop) error {
	if len(loops) == 0 {
		<-ctx.Done()
		return ctx.Err()
	}
	errs := make(chan error, len(loops))
	for _, loop := range loops {
		go func(loop maintenanceLoop) {
			errs <- loop(ctx)
		}(loop)
	}
	err := <-errs
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
