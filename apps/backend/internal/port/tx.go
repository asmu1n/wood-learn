package port

import "context"

type TxMode uint8

const (
	// WriteTx uses READ COMMITTED and can replay database-only work after a deadlock or serialization failure.
	WriteTx TxMode = iota
	// ReadSnapshot uses a read-only REPEATABLE READ transaction.
	ReadSnapshot
	// WriteTxOnce uses READ COMMITTED with a single attempt.
	WriteTxOnce
)

type TxManager interface {
	WithinTx(ctx context.Context, mode TxMode, fn func(context.Context) error) error
	AfterCommit(ctx context.Context, fn func(context.Context))
}
