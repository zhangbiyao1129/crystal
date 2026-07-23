package admin

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// bootstrapEnv 启动一个隔离的 PostgreSQL 容器，顺序应用全部迁移，
// 并把三个 bootstrap 二进制静态编译后拷进容器内、以 localhost 连接运行，
// 从而在 docker-in-docker 场景下避免跨容器网络问题。
type bootstrapEnv struct {
	t         *testing.T
	container string
}

func newBootstrapEnv(t *testing.T) *bootstrapEnv {
	t.Helper()
	container := fmt.Sprintf("aura-u008a-%d", time.Now().UnixNano())
	if out, err := run("docker", "run", "-d", "--rm", "--name", container,
		"-e", "POSTGRES_DB=aura", "-e", "POSTGRES_USER=aura", "-e", "POSTGRES_PASSWORD=aura",
		"postgres:16.13-alpine3.23"); err != nil {
		t.Fatalf("start postgres: %v: %s", err, out)
	}
	env := &bootstrapEnv{t: t, container: container}
	t.Cleanup(func() { _, _ = run("docker", "rm", "-f", container) })
	env.waitReady()
	env.applyMigrations()
	return env
}

func (e *bootstrapEnv) waitReady() {
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := run("docker", "exec", e.container, "psql", "-U", "aura", "-d", "aura", "-c", "SELECT 1"); err == nil {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	e.t.Fatal("postgres not ready")
}

func (e *bootstrapEnv) applyMigrations() {
	root := backendRoot()
	for _, name := range []string{"000001_identity.sql", "000002_catalog.sql", "000003_checkout.sql", "000004_assets_notifications.sql"} {
		data, err := os.ReadFile(filepath.Join(root, "db", "migrations", name))
		if err != nil {
			e.t.Fatalf("read %s: %v", name, err)
		}
		if out, err := runInput(data, "docker", "exec", "-i", e.container, "psql", "-v", "ON_ERROR_STOP=1", "-U", "aura", "-d", "aura"); err != nil {
			e.t.Fatalf("apply %s: %v: %s", name, err, out)
		}
	}
}

// runBootstrap 静态编译指定 bootstrap 命令，拷入 pg 容器并以 localhost 连接执行。
func (e *bootstrapEnv) runBootstrap(cmdDir string) {
	e.t.Helper()
	root := backendRoot()
	bin := filepath.Join(e.t.TempDir(), filepath.Base(cmdDir))
	build := exec.Command("go", "build", "-o", bin, "./cmd/"+cmdDir)
	build.Dir = root
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		e.t.Fatalf("build %s: %v: %s", cmdDir, err, out)
	}
	dst := "/tmp/" + filepath.Base(cmdDir)
	if out, err := run("docker", "cp", bin, e.container+":"+dst); err != nil {
		e.t.Fatalf("cp %s: %v: %s", cmdDir, err, out)
	}
	env := []string{"DATABASE_URL=postgres://aura:aura@localhost:5432/aura", "AURA_BOOTSTRAP_CONFIRM=" + cmdDir}
	switch cmdDir {
	case "bootstrap-admin":
		env = append(env,
			"AURA_BOOTSTRAP_ADMIN_CLERK_USER_ID=clerk-bootstrap-test",
			"AURA_BOOTSTRAP_ADMIN_EMAIL=admin@example.test",
		)
	case "bootstrap-shipping-rate":
		env = append(env, "AURA_BOOTSTRAP_SHIPPING_RATE_CENTS=1750")
	}
	args := []string{"exec"}
	for _, value := range env {
		args = append(args, "-e", value)
	}
	args = append(args, e.container, dst)
	if out, err := run("docker", args...); err != nil {
		e.t.Fatalf("run %s: %v: %s", cmdDir, err, out)
	}
}

func (e *bootstrapEnv) queryScalar(sql string) string {
	out, err := run("docker", "exec", e.container, "psql", "-tAX", "-U", "aura", "-d", "aura", "-c", sql)
	if err != nil {
		e.t.Fatalf("query %q: %v: %s", sql, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (e *bootstrapEnv) execSQL(sql string) {
	if out, err := run("docker", "exec", e.container, "psql", "-v", "ON_ERROR_STOP=1", "-U", "aura", "-d", "aura", "-c", sql); err != nil {
		e.t.Fatalf("execute %q: %v: %s", sql, err, out)
	}
}

func TestBootstrapAdmin(t *testing.T) {
	e := newBootstrapEnv(t)
	e.runBootstrap("bootstrap-admin")
	e.runBootstrap("bootstrap-admin") // 幂等
	if got := e.queryScalar("SELECT count(*) FROM users WHERE role='admin'"); got != "1" {
		t.Fatalf("admin count = %s, want 1 (idempotent)", got)
	}
	if got := e.queryScalar("SELECT clerk_user_id FROM users WHERE role='admin'"); got != "clerk-bootstrap-test" {
		t.Fatalf("admin clerk_user_id = %s, want clerk-bootstrap-test", got)
	}
	if got := e.queryScalar("SELECT email FROM users WHERE role='admin'"); got != "admin@example.test" {
		t.Fatalf("admin email = %s, want admin@example.test", got)
	}
}

func TestBootstrapShippingRate(t *testing.T) {
	e := newBootstrapEnv(t)
	e.runBootstrap("bootstrap-shipping-rate")
	e.runBootstrap("bootstrap-shipping-rate") // 幂等
	if got := e.queryScalar("SELECT count(*) FROM shipping_rates WHERE country='US' AND active"); got != "1" {
		t.Fatalf("active US shipping rate count = %s, want 1 (idempotent)", got)
	}
	if got := e.queryScalar("SELECT amount_cents FROM shipping_rates WHERE country='US' AND active"); got != "1750" {
		t.Fatalf("active US shipping rate = %s, want 1750", got)
	}
}

func TestBootstrapCatalog(t *testing.T) {
	e := newBootstrapEnv(t)
	e.runBootstrap("bootstrap-catalog")
	e.execSQL("UPDATE stone_prices SET unit_price_cents=999 WHERE active_to IS NULL AND stone_id=(SELECT id FROM stones WHERE sku='aqua')")
	e.runBootstrap("bootstrap-catalog") // 幂等
	if got := e.queryScalar("SELECT count(*) FROM stones WHERE active"); got != "6" {
		t.Fatalf("active stone count = %s, want 6 (idempotent)", got)
	}
	if got := e.queryScalar("SELECT string_agg(sku, ',' ORDER BY sku) FROM stones WHERE active"); got != "amethyst,aqua,citrine,clear,rose,smoky" {
		t.Fatalf("active stone SKUs = %s, want Web catalog SKUs", got)
	}
	if got := e.queryScalar("SELECT count(*) FROM uploaded_files WHERE status='uploaded'"); got != "6" {
		t.Fatalf("uploaded_files count = %s, want 6", got)
	}
	if got := e.queryScalar("SELECT count(*) FROM stone_prices WHERE active_to IS NULL"); got != "6" {
		t.Fatalf("open stone price count = %s, want 6", got)
	}
	if got := e.queryScalar("SELECT unit_price_cents FROM stone_prices WHERE active_to IS NULL AND stone_id=(SELECT id FROM stones WHERE sku='aqua')"); got != "1200" {
		t.Fatalf("aqua price = %s, want canonical 1200", got)
	}
	if got := e.queryScalar("SELECT count(*) FROM inventory"); got != "6" {
		t.Fatalf("inventory rows = %s, want 6", got)
	}
}

func backendRoot() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func run(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).CombinedOutput()
}

func runInput(input []byte, name string, args ...string) ([]byte, error) {
	c := exec.Command(name, args...)
	c.Stdin = bytes.NewReader(input)
	return c.CombinedOutput()
}
