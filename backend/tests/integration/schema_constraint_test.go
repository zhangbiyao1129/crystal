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

func TestSchemaConstraints(t *testing.T) {
	container := fmt.Sprintf("aura-u009-%d", time.Now().UnixNano())
	if output, err := schemaRun("docker", "run", "-d", "--rm", "--name", container, "-e", "POSTGRES_DB=aura", "-e", "POSTGRES_USER=aura", "-e", "POSTGRES_PASSWORD=aura", "postgres:16.13-alpine3.23"); err != nil {
		t.Fatalf("start PostgreSQL: %v: %s", err, output)
	}
	t.Cleanup(func() { _, _ = schemaRun("docker", "rm", "-f", container) })
	schemaWaitForPostgres(t, container)
	for _, name := range []string{"000001_identity.sql", "000002_catalog.sql", "000003_checkout.sql", "000004_assets_notifications.sql"} {
		migration, err := os.ReadFile(filepath.Join("..", "..", "db", "migrations", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if output, err := schemaRunInput(migration, "docker", "exec", "-i", container, "psql", "-v", "ON_ERROR_STOP=1", "-U", "aura", "-d", "aura"); err != nil {
			t.Fatalf("apply %s: %v: %s", name, err, output)
		}
	}
	seed := `
INSERT INTO users (public_id, clerk_user_id) VALUES ('0198f2a0-3b2c-7d4e-8f90-123456789abc', 'u009-user');
INSERT INTO uploaded_files (public_id, user_id, object_key, content_type, content_length, sha256, status, expires_at, uploaded_at)
VALUES ('0198f2a0-3b2c-7d4e-8f90-123456789abd', 1, 'u009-image', 'image/png', 10, repeat('a', 64), 'uploaded', now() + interval '1 hour', now());
INSERT INTO stones (public_id, sku, name, inventory_mode, image_file_id) VALUES ('0198f2a0-3b2c-7d4e-8f90-123456789abe', 'u009-stone', 'Stone', 'finite', 1);
INSERT INTO inventory (stone_id, on_hand) VALUES (1, 1);
INSERT INTO designs (public_id, user_id, bead_size_mm, wrist_cm) VALUES ('0198f2a0-3b2c-7d4e-8f90-123456789abf', 1, 8, 18);
INSERT INTO design_items (design_id, stone_id, position, bead_count) VALUES (1, 1, 1, 1);
`
	if output, err := schemaRunInput([]byte(seed), "docker", "exec", "-i", container, "psql", "-v", "ON_ERROR_STOP=1", "-U", "aura", "-d", "aura"); err != nil {
		t.Fatalf("seed schema: %v: %s", err, output)
	}
	checks := []struct {
		name string
		sql  string
		want string
	}{
		{"catalog bead size", "INSERT INTO designs (public_id, user_id, bead_size_mm, wrist_cm) VALUES ('0198f2a0-3b2c-7d4e-8f90-123456789ac0', 1, 3, 18)", "designs_bead_size_mm_check"},
		{"catalog duplicate position", "INSERT INTO design_items (design_id, stone_id, position, bead_count) VALUES (1, 1, 1, 2)", "design_items_pkey"},
		{"checkout currency", "INSERT INTO shipping_rates (public_id, name, amount_cents, country) VALUES ('0198f2a0-3b2c-7d4e-8f90-123456789ac1', 'Bad', 1, 'CA')", "shipping_rates_country_check"},
		{"assets content type", "INSERT INTO uploaded_files (public_id, user_id, object_key, content_type, content_length, sha256, expires_at) VALUES ('0198f2a0-3b2c-7d4e-8f90-123456789ac2', 1, 'u009-bad', 'image/gif', 10, repeat('b', 64), now() + interval '1 hour')", "uploaded_files_content_type_check"},
		{"notifications physical device", "INSERT INTO device_push_tokens (public_id, user_id, token, platform, native_build_id, native_device_id_sha256, native_is_physical) VALUES ('0198f2a0-3b2c-7d4e-8f90-123456789ac3', 1, 'u009-token', 'ios', 'build', repeat('a', 64), false)", "device_push_tokens_native_is_physical_check"},
	}
	for _, check := range checks {
		output, err := schemaRunInput([]byte(check.sql), "docker", "exec", "-i", container, "psql", "-v", "ON_ERROR_STOP=1", "-U", "aura", "-d", "aura")
		if err == nil || !strings.Contains(string(output), check.want) {
			t.Errorf("%s: output=%s err=%v", check.name, output, err)
		}
	}
}

func TestUUIDv4PublicIDRejected(t *testing.T) {
	container := fmt.Sprintf("aura-u009-uuid-%d", time.Now().UnixNano())
	if output, err := schemaRun("docker", "run", "-d", "--rm", "--name", container, "-e", "POSTGRES_DB=aura", "-e", "POSTGRES_USER=aura", "-e", "POSTGRES_PASSWORD=aura", "postgres:16.13-alpine3.23"); err != nil {
		t.Fatalf("start PostgreSQL: %v: %s", err, output)
	}
	t.Cleanup(func() { _, _ = schemaRun("docker", "rm", "-f", container) })
	schemaWaitForPostgres(t, container)
	for _, name := range []string{"000001_identity.sql", "000002_catalog.sql", "000003_checkout.sql", "000004_assets_notifications.sql"} {
		migration, err := os.ReadFile(filepath.Join("..", "..", "db", "migrations", name))
		if err != nil { t.Fatalf("read %s: %v", name, err) }
		if output, err := schemaRunInput(migration, "docker", "exec", "-i", container, "psql", "-v", "ON_ERROR_STOP=1", "-U", "aura", "-d", "aura"); err != nil { t.Fatalf("apply %s: %v: %s", name, err, output) }
	}
	output, err := schemaRunInput([]byte("INSERT INTO users (public_id, clerk_user_id) VALUES ('0198f2a0-3b2c-4d5e-8f90-123456789abc', 'u009-v4');"), "docker", "exec", "-i", container, "psql", "-v", "ON_ERROR_STOP=1", "-U", "aura", "-d", "aura")
	if err == nil || !strings.Contains(string(output), "users_public_id_check") { t.Fatalf("UUIDv4 accepted: %v: %s", err, output) }
}

func schemaWaitForPostgres(t *testing.T, container string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := schemaRun("docker", "exec", container, "psql", "-U", "aura", "-d", "aura", "-c", "SELECT 1"); err == nil { return }
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatal("PostgreSQL did not become ready")
}

func schemaRun(name string, args ...string) ([]byte, error) { return exec.Command(name, args...).CombinedOutput() }
func schemaRunInput(input []byte, name string, args ...string) ([]byte, error) {
	command := exec.Command(name, args...)
	command.Stdin = bytes.NewReader(input)
	return command.CombinedOutput()
}
