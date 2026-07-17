package integration

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDuplicateClerkUserRejected(t *testing.T) {
	migrationPath := filepath.Join("..", "..", "db", "migrations", "000001_identity.sql")
	migration, err := os.ReadFile(migrationPath)
	if err != nil {
		t.Fatalf("read identity migration: %v", err)
	}

	containerName := fmt.Sprintf("aura-u007-%d", time.Now().UnixNano())
	if output, err := run("docker", "run", "-d", "--rm", "--name", containerName, "-e", "POSTGRES_DB=aura", "-e", "POSTGRES_USER=aura", "-e", "POSTGRES_PASSWORD=aura", "postgres:16.13-alpine3.23"); err != nil {
		t.Fatalf("start PostgreSQL: %v: %s", err, output)
	}
	t.Cleanup(func() { _, _ = run("docker", "rm", "-f", containerName) })

	waitForPostgres(t, containerName)
	if output, err := runInput(migration, "docker", "exec", "-i", containerName, "psql", "-v", "ON_ERROR_STOP=1", "-U", "aura", "-d", "aura"); err != nil {
		t.Fatalf("apply identity migration: %v: %s", err, output)
	}

	const firstInsert = "INSERT INTO users (public_id, clerk_user_id) VALUES ('0198f2a0-3b2c-7d4e-8f90-123456789abc', 'user_duplicate');"
	if output, err := runInput([]byte(firstInsert), "docker", "exec", "-i", containerName, "psql", "-v", "ON_ERROR_STOP=1", "-U", "aura", "-d", "aura"); err != nil {
		t.Fatalf("insert initial user: %v: %s", err, output)
	}
	const duplicateClerkUserInsert = "INSERT INTO users (public_id, clerk_user_id) VALUES ('0198f2a0-3b2c-7d4e-8f90-123456789abd', 'user_duplicate');"
	output, err := runInput([]byte(duplicateClerkUserInsert), "docker", "exec", "-i", containerName, "psql", "-v", "ON_ERROR_STOP=1", "-U", "aura", "-d", "aura")
	if err == nil {
		t.Fatal("duplicate clerk_user_id insertion succeeded")
	}
	if !strings.Contains(string(output), "users_clerk_user_id_key") {
		t.Fatalf("duplicate insertion did not report clerk_user_id unique constraint: %s", output)
	}
}

func waitForPostgres(t *testing.T, containerName string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := run("docker", "exec", containerName, "psql", "-U", "aura", "-d", "aura", "-c", "SELECT 1"); err == nil {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatal("PostgreSQL did not become ready")
}

func run(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).CombinedOutput()
}

func runInput(input []byte, name string, args ...string) ([]byte, error) {
	command := exec.Command(name, args...)
	command.Stdin = bytes.NewReader(input)
	return command.CombinedOutput()
}
