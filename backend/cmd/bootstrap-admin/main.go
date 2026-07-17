// Command bootstrap-admin idempotently ensures a single admin user exists.
package main

import (
	"context"
	"log"
	"os"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func main() {
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatalf("connect: %v", err)
	}
	defer conn.Close(ctx)

	publicID, err := uuid.NewV7()
	if err != nil {
		log.Fatalf("uuidv7: %v", err)
	}
	// clerk_user_id 唯一，冲突时升级为 admin，保证幂等。
	if _, err := conn.Exec(ctx,
		`INSERT INTO users (public_id, clerk_user_id, email, role)
		 VALUES ($1, $2, $3, 'admin')
		 ON CONFLICT (clerk_user_id) DO UPDATE SET role = 'admin'`,
		publicID, "aura-bootstrap-admin", "admin@aura.local"); err != nil {
		log.Fatalf("upsert admin: %v", err)
	}
}
