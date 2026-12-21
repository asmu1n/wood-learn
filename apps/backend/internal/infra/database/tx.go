package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"wood-learn/backend/ent"
	"wood-learn/backend/internal/port"
)

type txKey struct {
	manager *Manager
}

type txState struct {
	client      *ent.Client
	mode        port.TxMode
	rollback    error
	afterCommit []func(context.Context)
}

// Clients exposes database access to repositories. Applications own transaction boundaries.
type Clients interface {
	Cli(context.Context) *ent.Client
	WriteClient(context.Context) (*ent.Client, error)
	SnapshotClient(context.Context) (*ent.Client, error)
}

type Manager struct {
	client *ent.Client
}

var _ port.TxManager = (*Manager)(nil)

func NewManager(client *ent.Client) *Manager {
	return &Manager{client: client}
}

func (m *Manager) state(ctx context.Context) *txState {
	state, _ := ctx.Value(txKey{manager: m}).(*txState)
	return state
}

func (m *Manager) Cli(ctx context.Context) *ent.Client {
	if state := m.state(ctx); state != nil {
		return state.client
	}
	return m.client
}

// AfterCommit 在外层事务提交成功后执行回调，事务外调用时立即执行。
func (m *Manager) AfterCommit(ctx context.Context, fn func(context.Context)) {
	if fn == nil {
		return
	}
	if state := m.state(ctx); state != nil {
		state.afterCommit = append(state.afterCommit, fn)
		return
	}
	runAfterCommit(ctx, fn)
}

// WithinTx 复用 context 中模式兼容的事务，或创建事务执行回调。
// 最外层调用负责提交和执行已登记的回调。
func (m *Manager) WithinTx(ctx context.Context, mode port.TxMode, fn func(context.Context) error) error {
	if state := m.state(ctx); state != nil {
		return state.join(ctx, mode, fn)
	}

	options := sql.TxOptions{Isolation: sql.LevelReadCommitted}
	attempts := 1
	switch mode {
	case port.WriteTx:
		attempts = 3
	case port.WriteTxOnce:
	case port.ReadSnapshot:
		options = sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}
	default:
		return fmt.Errorf("invalid transaction mode %d", mode)
	}

	for attempt := 1; ; attempt++ {
		hooks, err := m.run(ctx, mode, &options, fn)
		if err == nil {
			for _, hook := range hooks {
				runAfterCommit(ctx, hook)
			}
			return nil
		}
		if attempt == attempts || !isRetryable(err) {
			return err
		}
		timer := time.NewTimer(time.Duration(attempt) * 10 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *txState) join(ctx context.Context, mode port.TxMode, fn func(context.Context) error) (err error) {
	finished := false
	defer func() {
		if !finished {
			s.abort(errors.New("nested transaction panicked"))
		}
	}()

	switch {
	case s.rollback != nil:
		err = s.rollback
	case mode == s.mode || mode == port.WriteTx && s.mode == port.WriteTxOnce:
		err = fn(ctx)
	default:
		err = fmt.Errorf("transaction mode %d is incompatible with active mode %d", mode, s.mode)
	}
	s.abort(err)
	finished = true
	return err
}

func (s *txState) abort(err error) {
	if err != nil && s.rollback == nil {
		s.rollback = err
	}
}

func (m *Manager) run(ctx context.Context, mode port.TxMode, options *sql.TxOptions,
	fn func(context.Context) error,
) (hooks []func(context.Context), err error) {
	tx, err := m.client.BeginTx(ctx, options)
	if err != nil {
		return nil, fmt.Errorf("begin transaction: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			if rbErr := tx.Rollback(); rbErr != nil && !errors.Is(rbErr, sql.ErrTxDone) {
				err = errors.Join(err, fmt.Errorf("rollback transaction: %w", rbErr))
			}
		}
	}()

	state := &txState{client: tx.Client(), mode: mode}
	txCtx := context.WithValue(ctx, txKey{manager: m}, state)
	if err := fn(txCtx); err != nil {
		return nil, err
	}
	if state.rollback != nil {
		return nil, state.rollback
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit transaction: %w", err)
	}
	committed = true
	return state.afterCommit, nil
}

func isRetryable(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "40P01" || pgErr.Code == "40001")
}

func runAfterCommit(ctx context.Context, fn func(context.Context)) {
	defer func() {
		if value := recover(); value != nil {
			slog.ErrorContext(ctx, "after-commit callback panicked", "event", "database.after_commit_failed",
				"panic_type", fmt.Sprintf("%T", value))
		}
	}()
	fn(ctx)
}

// WriteClient is for queries that require a transaction-held lock.
func (m *Manager) WriteClient(ctx context.Context) (*ent.Client, error) {
	if state := m.state(ctx); state != nil && state.mode != port.ReadSnapshot {
		return state.client, nil
	}
	return nil, errors.New("active write transaction required")
}

func (m *Manager) SnapshotClient(ctx context.Context) (*ent.Client, error) {
	if state := m.state(ctx); state != nil && state.mode == port.ReadSnapshot {
		return state.client, nil
	}
	return nil, errors.New("active read snapshot required")
}
