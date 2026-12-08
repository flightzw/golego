package dbm

import "context"

type TxRunner interface {
	InTx(ctx context.Context, fn func(ctx context.Context) error) error
}
