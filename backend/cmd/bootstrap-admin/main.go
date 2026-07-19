// Command bootstrap-admin idempotently ensures a single admin user exists.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func main() {
	if os.Getenv("AURA_BOOTSTRAP_CONFIRM") != "bootstrap-admin" {
		log.Fatal("AURA_BOOTSTRAP_CONFIRM must equal bootstrap-admin")
	}
	clerkUserID := strings.TrimSpace(os.Getenv("AURA_BOOTSTRAP_ADMIN_CLERK_USER_ID"))
	if clerkUserID == "" {
		log.Fatal("AURA_BOOTSTRAP_ADMIN_CLERK_USER_ID is required")
	}
	email := strings.TrimSpace(os.Getenv("AURA_BOOTSTRAP_ADMIN_EMAIL"))
	if email == "" {
		log.Fatal("AURA_BOOTSTRAP_ADMIN_EMAIL is required")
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
	// clerk_user_id 唯一，冲突时升级为 admin，保证幂等。
	if _, err := conn.Exec(ctx,
		`INSERT INTO users (public_id, clerk_user_id, email, role)
		 VALUES ($1, $2, $3, 'admin')
		 ON CONFLICT (clerk_user_id) DO UPDATE SET role = 'admin', email = EXCLUDED.email`,
		publicID, clerkUserID, email); err != nil {
		log.Fatalf("upsert admin: %v", err)
	}
	fmt.Println("bootstrap_admin=complete")
}
