package tx

import (
	"context"

	"gorm.io/gorm"

	"github.com/flightzw/golego/dbm"
)

var _ dbm.TxRunner = (*Runner)(nil)

type transactionKey struct{}

func GetTxDBContext(ctx context.Context) *gorm.DB {
	if tx, ok := ctx.Value(transactionKey{}).(*gorm.DB); ok {
		return tx
	}
	return nil
}

type Runner struct {
	db *gorm.DB
}

func NewRunner(db *gorm.DB) *Runner {
	return &Runner{db: db}
}

func (d *Runner) DB(ctx context.Context) *gorm.DB {
	if tx, ok := ctx.Value(transactionKey{}).(*gorm.DB); ok && tx != nil {
		return tx.WithContext(ctx)
	}
	return d.db.WithContext(ctx)
}

func (d *Runner) InTx(ctx context.Context, fn func(context.Context) error) error {
	return d.DB(ctx).Transaction(func(tx *gorm.DB) error { return fn(context.WithValue(ctx, transactionKey{}, tx)) })
}
