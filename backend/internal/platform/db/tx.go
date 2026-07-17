package db

import "context"

type TransactionStarter interface {
	Begin(context.Context) (TxStore, error)
}

type TxStore interface {
	Create(string)
	Commit(context.Context) error
	Rollback(context.Context) error
}

func WithTransaction(ctx context.Context, starter TransactionStarter, run func(TxStore) error) (err error) {
	tx, err := starter.Begin(ctx)
	if err != nil {
		return err
	}

	defer func() {
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	if err = run(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
