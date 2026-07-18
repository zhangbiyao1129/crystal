package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/zhangxiuzi/crystal/backend/internal/order"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	service := order.NewExpiryService(time.Now)
	worker := order.NewExpiryWorker(service, time.Minute)
	if err := worker.Run(ctx); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}
