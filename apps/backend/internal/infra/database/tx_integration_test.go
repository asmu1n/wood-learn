package database_test

import (
	"context"
	"errors"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"wood-learn/backend/ent/documentembedding"
	userent "wood-learn/backend/ent/user"
	knowledgeapp "wood-learn/backend/internal/app/knowledge"
	quizapp "wood-learn/backend/internal/app/quiz"
	"wood-learn/backend/internal/infra/database"
	knowledgedomain "wood-learn/backend/internal/module/knowledge"
	knowledgerepo "wood-learn/backend/internal/module/knowledge/repo"
	"wood-learn/backend/internal/module/knowledge/repo/semantic"
	quizdomain "wood-learn/backend/internal/module/quiz"
	quizrepo "wood-learn/backend/internal/module/quiz/repo"
	"wood-learn/backend/internal/module/user"
	userrepo "wood-learn/backend/internal/module/user/repo"
	"wood-learn/backend/internal/pkg/response"
	"wood-learn/backend/internal/port"
)

type documentTaskCheck struct {
	*quizrepo.QuizRepository
	afterRead func()
}

func (c documentTaskCheck) HasActiveDocumentTask(ctx context.Context, ownerID, id string) (bool, error) {
	active, err := c.QuizRepository.HasActiveDocumentTask(ctx, ownerID, id)
	if err == nil && !active {
		c.afterRead()
	}
	return active, err
}

// WOOD_TEST_POSTGRES_DSN must point to a disposable Postgres database.
func TestPostgresTransactions(t *testing.T) {
	dsn := os.Getenv("WOOD_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("WOOD_TEST_POSTGRES_DSN is not set")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	open := func() *database.Manager {
		t.Helper()
		client, err := database.OpenPostgres(ctx, dsn)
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
				return &pgconn.PgError{Code: "40P01", Message: "simulated deadlock"}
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

	t.Run("document delete serializes with quiz creation", func(t *testing.T) {
		owner, err := users.FindOrCreateUser(ctx, user.WeChatIdentity{AppID: "test", OpenID: uuid.NewString()})
		if err != nil {
			t.Fatal(err)
		}
		req := quizdomain.Request{Topic: "fixture", QuestionCount: 3}
		otherQuiz := quizapp.NewService(quizrepo.NewQuizRepository(other), nil, other, knowledgerepo.NewKnowledgeRepository(other), nil)
		requireStatus := func(err error, status int) {
			t.Helper()
			var bizErr *response.BizError
			if !errors.As(err, &bizErr) || bizErr.HTTPCode() != status {
				t.Fatalf("error = %v, want HTTP %d", err, status)
			}
		}
		createReady := func() string {
			t.Helper()
			doc, err := knowledge.Upload(ctx, owner, "fixture.txt", []byte("reference"))
			if err != nil {
				t.Fatal(err)
			}
			job, err := documents.ClaimDocument(ctx, time.Minute)
			if err != nil || job == nil || job.ID != doc.ID {
				t.Fatalf("claim = %v, error = %v, want document %s", job, err, doc.ID)
			}
			if err := documents.FinishDocument(ctx, *job, []string{"reference"}, ""); err != nil {
				t.Fatal(err)
			}
			return doc.ID
		}
		req.DocumentID = createReady()
		check := documentTaskCheck{QuizRepository: quizzes, afterRead: func() {
			// 删除尚未执行，另一条连接已开始创建引用同一文档的任务。
			blocked, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
			defer cancel()
			if _, err := otherQuiz.CreateTask(blocked, owner, req); !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("create during delete = %v, want deadline exceeded", err)
			}
		}}
		deleting := knowledgeapp.NewService(documents, tx, users, check, 2, nil, 0, nil)
		if err := deleting.Delete(ctx, owner, req.DocumentID); err != nil {
			t.Fatal(err)
		}
		_, err = otherQuiz.CreateTask(ctx, owner, req)
		requireStatus(err, 404)

		req.DocumentID = createReady()
		if _, err := otherQuiz.CreateTask(ctx, owner, req); err != nil {
			t.Fatal(err)
		}
		requireStatus(knowledge.Delete(ctx, owner, req.DocumentID), 409)
	})

	t.Run("submission conflict keeps write transaction usable", func(t *testing.T) {
		err := tx.WithinTx(ctx, port.WriteTx, func(ctx context.Context) error {
			owner, err := users.FindOrCreateUser(ctx, user.WeChatIdentity{AppID: "test", OpenID: uuid.NewString()})
			if err != nil {
				return err
			}
			task, err := quizzes.CreateTask(ctx, owner, quizdomain.Request{Topic: "fixture"})
			if err != nil {
				return err
			}
			submission := quizdomain.Submission{OwnerID: owner, QuizID: task, IdempotencyKey: uuid.NewString()}
			first, created, err := quizzes.SaveSubmission(ctx, submission)
			if err != nil {
				return err
			}
			if !created {
				t.Error("first submission was not created")
			}
			again, created, err := quizzes.SaveSubmission(ctx, submission)
			if err != nil {
				return err
			}
			if created || again.ID != first.ID {
				t.Errorf("replayed submission = %q, created = %v", again.ID, created)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("cosine ranking ownership and cascade", func(t *testing.T) {
		owner, err := users.FindOrCreateUser(ctx, user.WeChatIdentity{AppID: "test", OpenID: uuid.NewString()})
		if err != nil {
			t.Fatal(err)
		}
		doc, err := knowledge.Upload(ctx, owner, "vectors.txt", []byte("example"))
		if err != nil {
			t.Fatal(err)
		}
		index := semantic.New(tx)
		a, b := make([]float32, knowledgedomain.EmbeddingDimensions), make([]float32, knowledgedomain.EmbeddingDimensions)
		a[0], b[1] = 1, 1
		batch := []knowledgedomain.ChunkEmbedding{{Position: 0, Values: a}, {Position: 1, Values: b}}
		for range 2 {
			if err := index.Save(ctx, owner, doc.ID, "fixture", batch); err != nil {
				t.Fatal(err)
			}
		}
		positions, err := index.Nearest(ctx, owner, doc.ID, "fixture", b, 2)
		if err != nil || !reflect.DeepEqual(positions, []int{1, 0}) {
			t.Fatalf("ranking = %v, err = %v", positions, err)
		}
		positions, err = index.Nearest(ctx, uuid.NewString(), doc.ID, "fixture", b, 2)
		if err != nil || len(positions) != 0 {
			t.Fatalf("foreign ranking = %v, err = %v", positions, err)
		}
		if err := knowledge.Delete(ctx, owner, doc.ID); err != nil {
			t.Fatal(err)
		}
		remaining, err := tx.Cli(ctx).DocumentEmbedding.Query().Where(documentembedding.DocumentIDEQ(doc.ID)).Count(ctx)
		if err != nil || remaining != 0 {
			t.Fatalf("embeddings after deletion = %d, err = %v", remaining, err)
		}
	})
}
