package database_test

import (
	"context"
	"errors"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/google/uuid"

	userent "wood-learn/backend/ent/user"
	knowledgeapp "wood-learn/backend/internal/app/knowledge"
	quizapp "wood-learn/backend/internal/app/quiz"
	"wood-learn/backend/internal/infra/database"
	knowledgerepo "wood-learn/backend/internal/module/knowledge/repo"
	quizrepo "wood-learn/backend/internal/module/quiz/repo"
	"wood-learn/backend/internal/module/user"
	userrepo "wood-learn/backend/internal/module/user/repo"
	"wood-learn/backend/internal/port"
)

// WOOD_TEST_MYSQL_DSN must point to a disposable MySQL database.
func TestMySQLTransactions(t *testing.T) {
	dsn := os.Getenv("WOOD_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("WOOD_TEST_MYSQL_DSN is not set")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	open := func() *database.Manager {
		t.Helper()
		client, err := database.OpenMySQL(ctx, dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = client.Close() })
		return database.NewManager(client)
	}
	tx, other := open(), open()
	users := userrepo.NewUserRepository(tx)
	quizzes := quizrepo.NewQuizRepository(tx)
	documents := knowledgerepo.NewKnowledgeRepository(tx)
	knowledge := knowledgeapp.NewService(documents, tx, users, quizzes, 2, nil, 0, nil)
	quota := quizapp.NewImageQuota(quizzes, tx, users)

	t.Run("nested rollback across repositories", func(t *testing.T) {
		var ownerID, documentID string
		var called bool
		stop := errors.New("abort nested change")
		err := tx.WithinTx(ctx, port.WriteTx, func(ctx context.Context) error {
			var err error
			ownerID, err = users.FindOrCreateUser(ctx, user.WeChatIdentity{AppID: "test", OpenID: uuid.NewString()})
			if err != nil {
				return err
			}
			err = tx.WithinTx(ctx, port.WriteTx, func(ctx context.Context) error {
				doc, err := knowledge.Upload(ctx, ownerID, "test.txt", []byte("sample"))
				if err != nil {
					return err
				}
				documentID = doc.ID
				tx.AfterCommit(ctx, func(context.Context) { called = true })
				return stop
			})
			if !errors.Is(err, stop) {
				return err
			}
			return nil
		})
		if !errors.Is(err, stop) || called || ownerID == "" || documentID == "" {
			t.Fatalf("err = %v, callback called = %v, owner = %q, document = %q", err, called, ownerID, documentID)
		}
		userExists, err := other.Cli(ctx).User.Query().Where(userent.IDEQ(ownerID)).Exist(ctx)
		if err != nil || userExists {
			t.Fatalf("rolled-back user exists = %v, err = %v", userExists, err)
		}
		doc, err := documents.OwnedDocument(ctx, ownerID, documentID)
		if err != nil || doc != nil {
			t.Fatalf("rolled-back document = %v, err = %v", doc, err)
		}
	})

	t.Run("after commit and retry", func(t *testing.T) {
		var attempts int
		var order []int
		var owner string
		tx.AfterCommit(ctx, func(context.Context) { order = append(order, 0) })
		err := tx.WithinTx(ctx, port.WriteTx, func(ctx context.Context) error {
			attempts++
			var err error
			owner, err = users.FindOrCreateUser(ctx, user.WeChatIdentity{AppID: "test", OpenID: uuid.NewString()})
			if err != nil {
				return err
			}
			tx.AfterCommit(ctx, func(ctx context.Context) {
				order = append(order, 1)
				if _, err := users.Profile(ctx, owner); err != nil {
					t.Errorf("callback cannot read committed owner: %v", err)
				}
			})
			if attempts == 1 {
				return &mysql.MySQLError{Number: 1213, Message: "simulated deadlock"}
			}
			return tx.WithinTx(ctx, port.WriteTx, func(ctx context.Context) error {
				tx.AfterCommit(ctx, func(context.Context) { order = append(order, 2) })
				if !reflect.DeepEqual(order, []int{0}) {
					t.Errorf("callback executed before outer commit: %v", order)
				}
				return nil
			})
		})
		if err != nil || attempts != 2 || !reflect.DeepEqual(order, []int{0, 1, 2}) {
			t.Fatalf("err = %v, attempts = %d, callback order = %v", err, attempts, order)
		}
	})

	t.Run("reject incompatible scope and discard callbacks on failed commit", func(t *testing.T) {
		called := false
		err := tx.WithinTx(ctx, port.WriteTx, func(ctx context.Context) error {
			tx.AfterCommit(ctx, func(context.Context) { called = true })
			_ = tx.WithinTx(ctx, port.WriteTxOnce, func(context.Context) error {
				t.Error("single-attempt callback joined automatically retried transaction")
				return nil
			})
			return nil
		})
		if err == nil || called {
			t.Fatalf("err = %v, callback called = %v", err, called)
		}

		cancelled, cancel := context.WithCancel(ctx)
		defer cancel()
		err = tx.WithinTx(cancelled, port.WriteTx, func(ctx context.Context) error {
			tx.AfterCommit(ctx, func(context.Context) { called = true })
			cancel()
			return nil
		})
		if err == nil || called {
			t.Fatalf("commit after cancellation returned %v, callback called = %v", err, called)
		}
	})

	t.Run("concurrent reservations share one remaining grant", func(t *testing.T) {
		owner, err := users.FindOrCreateUser(ctx, user.WeChatIdentity{AppID: "test", OpenID: uuid.NewString()})
		if err != nil {
			t.Fatal(err)
		}
		otherQuota := quizapp.NewImageQuota(quizrepo.NewQuizRepository(other), other, userrepo.NewUserRepository(other))
		start := make(chan struct{})
		var results [2]int
		var errs [2]error
		ids := [2]string{uuid.NewString(), uuid.NewString()}
		var workers sync.WaitGroup
		for i, service := range []*quizapp.ImageQuota{quota, otherQuota} {
			workers.Go(func() {
				<-start
				results[i], errs[i] = service.ReserveImages(ctx, owner, ids[i], "2026-01-01", 1, 1)
			})
		}
		close(start)
		workers.Wait()
		if errs[0] != nil || errs[1] != nil || results[0]+results[1] != 1 {
			t.Fatalf("grants = %v, errors = %v", results, errs)
		}
		winner := results[1]
		grant, err := otherQuota.ReserveImages(ctx, owner, ids[winner], "2026-01-01", 1, 1)
		if err != nil || grant != 1 {
			t.Fatalf("repeated grant = %d, err = %v", grant, err)
		}
	})
}
