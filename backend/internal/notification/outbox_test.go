package notification

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

type recordingExecutor struct {
	query string
	args  []any
}

func (r *recordingExecutor) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	r.query = query
	r.args = args
	return pgconn.CommandTag{}, nil
}

func TestOutboxIsTransactional(t *testing.T) {
	executor := &recordingExecutor{}
	payload := map[string]any{
		"action":    "payment.succeeded",
		"target_id": "0198f2a0-3b2c-7d4e-8f90-123456789abc",
	}

	if err := EnqueueTx(context.Background(), executor, "payment.succeeded", payload); err != nil {
		t.Fatalf("enqueue outbox job: %v", err)
	}
	if !strings.Contains(executor.query, "INSERT INTO outbox_jobs") {
		t.Fatalf("query = %q, want transactional outbox insert", executor.query)
	}
	if len(executor.args) != 2 || executor.args[0] != "payment.succeeded" {
		t.Fatalf("args = %#v, want topic and JSON payload", executor.args)
	}

	var got map[string]any
	payloadBytes, ok := executor.args[1].([]byte)
	if !ok {
		t.Fatalf("payload argument type = %T, want []byte", executor.args[1])
	}
	if err := json.Unmarshal(payloadBytes, &got); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if got["action"] != payload["action"] || got["target_id"] != payload["target_id"] {
		t.Fatalf("payload = %#v, want %#v", got, payload)
	}
}
