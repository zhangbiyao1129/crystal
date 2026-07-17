package integration

import (
	"context"
	"errors"
	"testing"

	"github.com/zhangxiuzi/crystal/backend/internal/platform/db"
)

func TestTransactionRollback(t *testing.T) {
	store := newMemoryStore()
	rollback := errors.New("rollback")

	err := db.WithTransaction(context.Background(), store, func(tx db.TxStore) error {
		tx.Create("user-1")
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("transaction error = %v, want rollback error", err)
	}
	if store.Has("user-1") {
		t.Fatal("rollback left user row")
	}
}

type memoryStore struct {
	rows map[string]struct{}
}

func newMemoryStore() *memoryStore {
	return &memoryStore{rows: make(map[string]struct{})}
}

func (store *memoryStore) Begin(context.Context) (db.TxStore, error) {
	return &memoryTransaction{store: store, pending: make(map[string]struct{})}, nil
}

func (store *memoryStore) Has(id string) bool {
	_, exists := store.rows[id]
	return exists
}

type memoryTransaction struct {
	store   *memoryStore
	pending map[string]struct{}
}

func (tx *memoryTransaction) Create(id string) {
	tx.pending[id] = struct{}{}
}

func (tx *memoryTransaction) Commit(context.Context) error {
	for id := range tx.pending {
		tx.store.rows[id] = struct{}{}
	}
	return nil
}

func (tx *memoryTransaction) Rollback(context.Context) error {
	tx.pending = nil
	return nil
}
