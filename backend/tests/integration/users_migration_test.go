package integration

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDuplicateClerkUserRejected(t *testing.T) {
	composeProject := startIsolatedPostgres(t)
	migrationPath := filepath.Join(repoRoot(t), "backend", "db", "migrations", "000001_identity.sql")
	applyMigration(t, composeProject, migrationPath)

	const publicID = "018f6d5a-81e0-7abc-8def-0123456789ab"
	execPSQL(t, composeProject, "INSERT INTO users (public_id, clerk_user_id) VALUES ('"+publicID+"', 'user_123')")
	output, exitCode := runPSQL(composeProject, "INSERT INTO users (public_id, clerk_user_id) VALUES ('018f6d5a-81e1-7abc-8def-0123456789ab', 'user_123')")

	if exitCode == 0 || !strings.Contains(output, "users_clerk_user_id_key") {
		t.Fatalf("duplicate clerk_user_id must be rejected; exit=%d output=%q", exitCode, output)
	}
}

func startIsolatedPostgres(t *testing.T) string {
	t.Helper()
	project := fmt.Sprintf("aura-u007-%d", os.Getpid())
	composeFile := filepath.Join(repoRoot(t), "infra", "compose", "docker-compose.yml")
	cmd := composeCommand("-p", project, "-f", composeFile, "up", "-d", "--wait", "postgres")
	cmd.Env = append(os.Environ(), "COMPOSE_PROJECT_NAME="+project)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("start isolated postgres: %v\n%s", err, output)
	}
	t.Cleanup(func() {
		cleanup := composeCommand("-p", project, "-f", composeFile, "down", "-v", "--remove-orphans")
		cleanup.Env = append(os.Environ(), "COMPOSE_PROJECT_NAME="+project)
		if output, err := cleanup.CombinedOutput(); err != nil {
			t.Logf("cleanup isolated postgres: %v\n%s", err, output)
		}
	})
	return project
}

func applyMigration(t *testing.T, project, migrationPath string) {
	t.Helper()
	migration, err := os.ReadFile(migrationPath)
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	output, exitCode := runPSQLWithInput(project, string(migration))
	if exitCode != 0 {
		t.Fatalf("apply migration failed; exit=%d output=%q", exitCode, output)
	}
}

func execPSQL(t *testing.T, project, sql string) {
	t.Helper()
	output, exitCode := runPSQL(project, sql)
	if exitCode != 0 {
		t.Fatalf("psql command failed; exit=%d output=%q", exitCode, output)
	}
}

func composeCommand(args ...string) *exec.Cmd {
	if path, err := exec.LookPath("docker-compose"); err == nil {
		return exec.Command(path, args...)
	}
	return exec.Command("docker", append([]string{"compose"}, args...)...)
}

func runPSQL(project, sql string) (string, int) {
	composeFile := filepath.Join(repoRootFromTest(), "infra", "compose", "docker-compose.yml")
	args := []string{"-p", project, "-f", composeFile, "exec", "-T", "postgres", "psql", "-v", "ON_ERROR_STOP=1", "-U", "aura", "-d", "aura", "-c", sql}
	cmd := composeCommand(args...)
	cmd.Env = append(os.Environ(), "COMPOSE_PROJECT_NAME="+project)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	err := cmd.Run()
	if err == nil {
		return output.String(), 0
	}
	if exitError, ok := err.(*exec.ExitError); ok {
		return output.String(), exitError.ExitCode()
	}
	return output.String(), 1
}

func runPSQLWithInput(project, input string) (string, int) {
	composeFile := filepath.Join(repoRootFromTest(), "infra", "compose", "docker-compose.yml")
	args := []string{"-p", project, "-f", composeFile, "exec", "-T", "postgres", "psql", "-v", "ON_ERROR_STOP=1", "-U", "aura", "-d", "aura"}
	cmd := composeCommand(args...)
	cmd.Env = append(os.Environ(), "COMPOSE_PROJECT_NAME="+project)
	cmd.Stdin = strings.NewReader(input)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	err := cmd.Run()
	if err == nil {
		return output.String(), 0
	}
	if exitError, ok := err.(*exec.ExitError); ok {
		return output.String(), exitError.ExitCode()
	}
	return output.String(), 1
}

func repoRoot(t *testing.T) string {
	t.Helper()
	return repoRootFromTest()
}

func repoRootFromTest() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}
