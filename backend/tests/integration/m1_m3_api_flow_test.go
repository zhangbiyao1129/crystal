package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestM1M3AuthenticatedAPIFlow(t *testing.T) {
	container := fmt.Sprintf("aura-m1-m3-pg-%d", time.Now().UnixNano())
	if output, err := schemaRun("docker", "run", "-d", "--rm", "--name", container,
		"-p", "127.0.0.1::5432",
		"-e", "POSTGRES_DB=aura", "-e", "POSTGRES_USER=aura", "-e", "POSTGRES_PASSWORD=aura",
		"postgres:16.13-alpine3.23"); err != nil {
		t.Fatalf("start PostgreSQL: %v: %s", err, output)
	}
	t.Cleanup(func() { _, _ = schemaRun("docker", "rm", "-f", container) })
	schemaWaitForPostgres(t, container)

	root := repoRootFromTest()
	for _, name := range []string{
		"000001_identity.sql",
		"000002_catalog.sql",
		"000003_checkout.sql",
		"000004_assets_notifications.sql",
	} {
		migration, err := os.ReadFile(filepath.Join(root, "backend", "db", "migrations", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if output, err := schemaRunInput(migration, "docker", "exec", "-i", container,
			"psql", "-v", "ON_ERROR_STOP=1", "-U", "aura", "-d", "aura"); err != nil {
			t.Fatalf("apply %s: %v: %s", name, err, output)
		}
	}

	portOutput, err := schemaRun("docker", "port", container, "5432/tcp")
	if err != nil {
		t.Fatalf("get PostgreSQL port: %v: %s", err, portOutput)
	}
	portText := strings.TrimSpace(string(portOutput))
	portText = portText[strings.LastIndex(portText, ":")+1:]
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatalf("parse PostgreSQL port %q: %v", portText, err)
	}

	ctx := context.Background()
	dsn := fmt.Sprintf("postgres://aura:aura@127.0.0.1:%d/aura?sslmode=disable", port)
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("create pool: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping PostgreSQL: %v", err)
	}

	stonePublicID := uuid.MustParse("0198f2a0-3b2c-7d4e-8f90-123456789abf")
	seedStatements := []struct {
		query string
		args  []any
	}{
		{
			query: `INSERT INTO users (public_id, clerk_user_id)
				VALUES ('0198f2a0-3b2c-7d4e-8f90-123456789abc', 'catalog-owner')`,
		},
		{
			query: `INSERT INTO uploaded_files (
				public_id, user_id, object_key, content_type, content_length, sha256,
				status, expires_at, uploaded_at
			) VALUES (
				'0198f2a0-3b2c-7d4e-8f90-123456789abd', 1, 'm1-m3-image',
				'image/png', 10, repeat('a', 64), 'uploaded',
				now() + interval '1 hour', now()
			)`,
		},
		{
			query: `INSERT INTO stones (public_id, sku, name, inventory_mode, image_file_id)
				VALUES ($1, 'm1-m3-stone', 'M1-M3 Stone', 'finite', 1)`,
			args: []any{stonePublicID},
		},
		{
			query: `INSERT INTO stone_prices (stone_id, currency, unit_price_cents, active_from)
				VALUES (1, 'USD', 100, now())`,
		},
		{
			query: `INSERT INTO inventory (stone_id, on_hand) VALUES (1, 100)`,
		},
	}
	for _, statement := range seedStatements {
		if _, err := pool.Exec(ctx, statement.query, statement.args...); err != nil {
			t.Fatalf("seed catalog: %v", err)
		}
	}

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate JWT key: %v", err)
	}
	publicKeyDER, err := x509.MarshalPKIXPublicKey(&privateKey.PublicKey)
	if err != nil {
		t.Fatalf("marshal JWT public key: %v", err)
	}
	publicKeyPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicKeyDER})
	baseURL := startM1M3API(t, dsn, string(publicKeyPEM))
	client := &http.Client{Timeout: 5 * time.Second}

	status, body := apiFlowRequest(t, client, baseURL, http.MethodGet, "/healthz", "", nil, "")
	if status != http.StatusOK {
		t.Fatalf("healthz status=%d body=%s, want 200", status, body)
	}

	status, body = apiFlowRequest(t, client, baseURL, http.MethodGet, "/stones", "", nil, "")
	if status != http.StatusOK {
		t.Fatalf("stones status=%d body=%s, want 200", status, body)
	}
	var stoneList struct {
		Items []struct {
			ID uuid.UUID `json:"id"`
		} `json:"items"`
	}
	decodeAPIData(t, body, &stoneList)
	if len(stoneList.Items) != 1 || stoneList.Items[0].ID != stonePublicID {
		t.Fatalf("stones=%s, want seeded active stone", body)
	}

	ownerToken := signM1M3JWT(t, privateKey, "m1-m3-owner", "owner@example.invalid")
	designBody := []byte(fmt.Sprintf(`{
		"bead_size_mm": 8,
		"wrist_cm": 18,
		"items": [{"stone_id": %q, "position": 1, "bead_count": 3}]
	}`, stonePublicID.String()))
	status, body = apiFlowRequest(t, client, baseURL, http.MethodPost, "/designs",
		ownerToken, designBody, "m1-m3-design-key-001")
	if status != http.StatusCreated {
		t.Fatalf("create design status=%d body=%s, want 201", status, body)
	}
	var savedDesign struct {
		ID uuid.UUID `json:"id"`
	}
	decodeAPIData(t, body, &savedDesign)
	if savedDesign.ID.Version() != 7 {
		t.Fatalf("design id=%s, want UUIDv7", savedDesign.ID)
	}
	replayStatus, replayBody := apiFlowRequest(t, client, baseURL, http.MethodPost, "/designs",
		ownerToken, designBody, "m1-m3-design-key-001")
	if replayStatus != http.StatusCreated || !jsonEquivalent([]byte(replayBody), []byte(body)) {
		t.Fatalf("design replay status=%d body=%s, want JSON-equivalent first response %s", replayStatus, replayBody, body)
	}
	conflictingDesignBody := bytes.Replace(designBody, []byte(`"wrist_cm": 18`), []byte(`"wrist_cm": 19`), 1)
	conflictStatus, conflictBody := apiFlowRequest(t, client, baseURL, http.MethodPost, "/designs",
		ownerToken, conflictingDesignBody, "m1-m3-design-key-001")
	if conflictStatus != http.StatusConflict || !strings.Contains(conflictBody, "IDEMPOTENCY_CONFLICT") {
		t.Fatalf("design conflict status=%d body=%s, want 409 IDEMPOTENCY_CONFLICT", conflictStatus, conflictBody)
	}
	var designCount int
	if err := pool.QueryRow(ctx, `
		SELECT count(*)
		FROM designs d
		JOIN users u ON u.id = d.user_id
		WHERE u.clerk_user_id = 'm1-m3-owner'
	`).Scan(&designCount); err != nil {
		t.Fatalf("count idempotent designs: %v", err)
	}
	if designCount != 1 {
		t.Fatalf("design count=%d, want one row after replay and conflict", designCount)
	}

	var ownerCount int
	if err := pool.QueryRow(ctx,
		"SELECT count(*) FROM users WHERE clerk_user_id = 'm1-m3-owner'",
	).Scan(&ownerCount); err != nil {
		t.Fatalf("count authenticated owner: %v", err)
	}
	if ownerCount != 1 {
		t.Fatalf("authenticated owner count=%d, want 1", ownerCount)
	}

	status, body = apiFlowRequest(t, client, baseURL, http.MethodPost,
		"/designs/"+savedDesign.ID.String()+"/quotes", ownerToken, nil, "m1-m3-quote-key-001")
	if status != http.StatusCreated {
		t.Fatalf("create quote status=%d body=%s, want 201", status, body)
	}
	var savedQuote struct {
		ID            uuid.UUID `json:"id"`
		SubtotalCents int64     `json:"subtotal_cents"`
		TotalCents    int64     `json:"total_cents"`
	}
	decodeAPIData(t, body, &savedQuote)
	if savedQuote.SubtotalCents != 300 || savedQuote.TotalCents != 300 {
		t.Fatalf("quote=%s, want subtotal/total 300", body)
	}

	status, body = apiFlowRequest(t, client, baseURL, http.MethodPut, "/cart",
		ownerToken,
		[]byte(fmt.Sprintf(`{"quote_ids":[%q]}`, savedQuote.ID.String())),
		"m1-m3-cart-key-001")
	if status != http.StatusOK {
		t.Fatalf("replace cart status=%d body=%s, want 200", status, body)
	}
	status, body = apiFlowRequest(t, client, baseURL, http.MethodGet, "/cart", ownerToken, nil, "")
	if status != http.StatusOK {
		t.Fatalf("get cart status=%d body=%s, want 200", status, body)
	}
	var savedCart struct {
		Items []struct {
			Quote struct {
				ID uuid.UUID `json:"id"`
			} `json:"quote"`
		} `json:"items"`
	}
	decodeAPIData(t, body, &savedCart)
	if len(savedCart.Items) != 1 || savedCart.Items[0].Quote.ID != savedQuote.ID {
		t.Fatalf("cart=%s, want one saved quote", body)
	}

	otherToken := signM1M3JWT(t, privateKey, "m1-m3-other", "other@example.invalid")
	status, body = apiFlowRequest(t, client, baseURL, http.MethodGet,
		"/designs/"+savedDesign.ID.String(), otherToken, nil, "")
	if status != http.StatusNotFound {
		t.Fatalf("cross-user design status=%d body=%s, want 404", status, body)
	}
}

func startM1M3API(t *testing.T, dsn, publicKeyPEM string) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve API port: %v", err)
	}
	address := listener.Addr().String()
	_ = listener.Close()

	root := repoRootFromTest()
	binary := filepath.Join(t.TempDir(), "aura-api")
	build := exec.Command("go", "build", "-o", binary, "./cmd/api")
	build.Dir = filepath.Join(root, "backend")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build API: %v: %s", err, output)
	}

	var logs bytes.Buffer
	process := exec.Command(binary)
	process.Dir = filepath.Join(root, "backend")
	process.Env = append(os.Environ(),
		"AURA_HTTP_ADDRESS="+address,
		"DATABASE_URL="+dsn,
		"AURA_JWT_PUBLIC_KEY_PEM="+publicKeyPEM,
	)
	process.Stdout = &logs
	process.Stderr = &logs
	if err := process.Start(); err != nil {
		t.Fatalf("start API: %v", err)
	}
	t.Cleanup(func() {
		if process.Process != nil {
			_ = process.Process.Kill()
		}
		_ = process.Wait()
	})

	baseURL := "http://" + address
	client := &http.Client{Timeout: time.Second}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		response, err := client.Get(baseURL + "/healthz")
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return baseURL
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatalf("API did not become ready: %s", logs.String())
	return ""
}

func signM1M3JWT(t *testing.T, privateKey *rsa.PrivateKey, subject, email string) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"sub":   subject,
		"email": email,
		"exp":   time.Now().Add(time.Hour).Unix(),
	})
	signed, err := token.SignedString(privateKey)
	if err != nil {
		t.Fatalf("sign JWT: %v", err)
	}
	return signed
}

func apiFlowRequest(t *testing.T, client *http.Client, baseURL, method, path, token string, body []byte, idempotencyKey string) (int, string) {
	t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequest(method, baseURL+path, reader)
	if err != nil {
		t.Fatalf("create %s %s request: %v", method, path, err)
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if idempotencyKey != "" {
		request.Header.Set("Idempotency-Key", idempotencyKey)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("request %s %s: %v", method, path, err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("read %s %s response: %v", method, path, err)
	}
	return response.StatusCode, string(data)
}

func decodeAPIData(t *testing.T, body string, target any) {
	t.Helper()
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &envelope); err != nil {
		t.Fatalf("decode API envelope %s: %v", body, err)
	}
	if len(envelope.Data) == 0 {
		t.Fatalf("API envelope has no data: %s", body)
	}
	if err := json.Unmarshal(envelope.Data, target); err != nil {
		t.Fatalf("decode API data %s: %v", body, err)
	}
}

func jsonEquivalent(left, right []byte) bool {
	var leftValue, rightValue any
	if json.Unmarshal(left, &leftValue) != nil || json.Unmarshal(right, &rightValue) != nil {
		return false
	}
	return reflect.DeepEqual(leftValue, rightValue)
}
