// Command bootstrap-shipping-rate idempotently ensures one active US shipping rate.
package main

import (
	"context"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func main() {
	if os.Getenv("AURA_BOOTSTRAP_CONFIRM") != "bootstrap-shipping-rate" {
		log.Fatal("AURA_BOOTSTRAP_CONFIRM must equal bootstrap-shipping-rate")
	}
	rawAmount := strings.TrimSpace(os.Getenv("AURA_BOOTSTRAP_SHIPPING_RATE_CENTS"))
	amountCents, err := strconv.ParseInt(rawAmount, 10, 64)
	if err != nil || amountCents <= 0 {
		log.Fatal("AURA_BOOTSTRAP_SHIPPING_RATE_CENTS must be a positive integer")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, strings.TrimSpace(os.Getenv("DATABASE_URL")))
	if err != nil {
		log.Fatalf("connect: %v", err)
	}
	defer conn.Close(ctx)

	publicID, err := uuid.NewV7()
	if err != nil {
		log.Fatalf("uuidv7: %v", err)
	}
	// one_active_us_shipping_rate 部分唯一索引 (country) WHERE active 保证至多一条有效记录。
	// 仅当不存在有效美国运费时插入，实现幂等。
	if _, err := conn.Exec(ctx,
		`INSERT INTO shipping_rates (public_id, name, amount_cents, country, active)
		 SELECT $1, $2, $3, 'US', true
		 WHERE NOT EXISTS (SELECT 1 FROM shipping_rates WHERE country = 'US' AND active)`,
		publicID, "Standard US Shipping", amountCents); err != nil {
		log.Fatalf("upsert shipping rate: %v", err)
	}
}
