package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zhangxiuzi/crystal/backend/internal/auth"
)

// authEnv 在共享 docker 网络上拉起 PostgreSQL，并把当前(验证器)容器接入该网络，
// 从而让容器内的 pgx 能按容器名连到 postgres（docker-in-docker 无宿主端口暴露）。
type authEnv struct {
	t         *testing.T
	network   string
	container string
	inNetwork bool
	pool      *pgxpool.Pool
	key       *rsa.PrivateKey
}

func newAuthEnv(t *testing.T) *authEnv {
	t.Helper()
	stamp := time.Now().UnixNano()
	network := fmt.Sprintf("aura-u011-net-%d", stamp)
	container := fmt.Sprintf("aura-u011-pg-%d", stamp)
	if out, err := authRun("docker", "network", "create", network); err != nil {
		t.Fatalf("create network: %v: %s", err, out)
	}
	t.Cleanup(func() { _, _ = authRun("docker", "network", "rm", network) })

	if out, err := authRun("docker", "run", "-d", "--rm", "--name", container,
		"--network", network,
		"-p", "127.0.0.1::5432",
		"-e", "POSTGRES_DB=aura", "-e", "POSTGRES_USER=aura", "-e", "POSTGRES_PASSWORD=aura",
		"postgres:16.13-alpine3.23"); err != nil {
		t.Fatalf("start postgres: %v: %s", err, out)
	}
	t.Cleanup(func() { _, _ = authRun("docker", "rm", "-f", container) })

	// 把当前容器接入同一网络（若在容器内运行）。
	inNetwork := false
	if self, err := os.Hostname(); err == nil {
		if out, err := authRun("docker", "network", "connect", network, self); err != nil {
			t.Logf("network connect self (%s) note: %v: %s", self, err, out)
		} else {
			inNetwork = true
			t.Cleanup(func() { _, _ = authRun("docker", "network", "disconnect", network, self) })
		}
	}

	e := &authEnv{t: t, network: network, container: container, inNetwork: inNetwork}
	e.waitReady()
	e.applyIdentityMigration()
	e.connectPool()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa key: %v", err)
	}
	e.key = key
	return e
}

func (e *authEnv) waitReady() {
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := authRun("docker", "exec", e.container, "psql", "-U", "aura", "-d", "aura", "-c", "SELECT 1"); err == nil {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	e.t.Fatal("postgres not ready")
}

func (e *authEnv) applyIdentityMigration() {
	root := repoRootFromTest()
	data, err := os.ReadFile(filepath.Join(root, "backend", "db", "migrations", "000001_identity.sql"))
	if err != nil {
		e.t.Fatalf("read migration: %v", err)
	}
	cmd := exec.Command("docker", "exec", "-i", e.container, "psql", "-v", "ON_ERROR_STOP=1", "-U", "aura", "-d", "aura")
	cmd.Stdin = bytes.NewReader(data)
	if out, err := cmd.CombinedOutput(); err != nil {
		e.t.Fatalf("apply migration: %v: %s", err, out)
	}
}

func (e *authEnv) connectPool() {
	host := e.container
	port := "5432"
	if !e.inNetwork {
		out, err := authRun("docker", "port", e.container, "5432/tcp")
		if err != nil {
			e.t.Fatalf("resolve postgres host port: %v: %s", err, out)
		}
		mapped := strings.TrimSpace(string(out))
		if index := strings.LastIndex(mapped, ":"); index >= 0 {
			host = mapped[:index]
			port = mapped[index+1:]
		} else {
			e.t.Fatalf("unexpected postgres port mapping: %q", mapped)
		}
	}
	dsn := fmt.Sprintf("postgres://aura:aura@%s:%s/aura", host, port)
	deadline := time.Now().Add(20 * time.Second)
	for {
		pool, err := pgxpool.New(context.Background(), dsn)
		if err == nil {
			if pingErr := pool.Ping(context.Background()); pingErr == nil {
				e.pool = pool
				e.t.Cleanup(pool.Close)
				return
			}
			pool.Close()
		}
		if time.Now().After(deadline) {
			e.t.Fatalf("connect pool to %s failed", dsn)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func (e *authEnv) signJWT(sub, email string) string {
	claims := jwt.MapClaims{"sub": sub, "email": email, "exp": time.Now().Add(time.Hour).Unix()}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	signed, err := token.SignedString(e.key)
	if err != nil {
		e.t.Fatalf("sign jwt: %v", err)
	}
	return signed
}

func (e *authEnv) countUsers(clerkID string) int {
	var n int
	if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM users WHERE clerk_user_id=$1", clerkID).Scan(&n); err != nil {
		e.t.Fatalf("count users: %v", err)
	}
	return n
}

func TestValidJWTCreatesLocalUser(t *testing.T) {
	e := newAuthEnv(t)
	mw := auth.Middleware(auth.NewVerifier(&e.key.PublicKey), e.pool)
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req.Header.Set("Authorization", "Bearer "+e.signJWT("clerk_u011_a", "a@example.invalid"))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200", rec.Code)
	}
	if got := e.countUsers("clerk_u011_a"); got != 1 {
		t.Fatalf("user count=%d, want 1", got)
	}
}

func TestRepeatedJWTDoesNotDuplicateUser(t *testing.T) {
	e := newAuthEnv(t)
	mw := auth.Middleware(auth.NewVerifier(&e.key.PublicKey), e.pool)
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	token := e.signJWT("clerk_u011_b", "b@example.invalid")
	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/me", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("iteration %d status=%d", i, rec.Code)
		}
	}
	if got := e.countUsers("clerk_u011_b"); got != 1 {
		t.Fatalf("user count=%d, want 1 (idempotent)", got)
	}
}

func TestConcurrentFirstLogin(t *testing.T) {
	e := newAuthEnv(t)
	mw := auth.Middleware(auth.NewVerifier(&e.key.PublicKey), e.pool)
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	token := e.signJWT("clerk_u011_c", "c@example.invalid")
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodGet, "/me", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
		}()
	}
	wg.Wait()
	if got := e.countUsers("clerk_u011_c"); got != 1 {
		t.Fatalf("user count=%d, want 1 (atomic upsert under concurrency)", got)
	}
}

func authRun(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).CombinedOutput()
}
