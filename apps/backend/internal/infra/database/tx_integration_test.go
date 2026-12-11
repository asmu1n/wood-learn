package database_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"
	"github.com/firebase/genkit/go/plugins/postgresql"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"wood-learn/backend/ent/documentembedding"
	userent "wood-learn/backend/ent/user"
	knowledgeapp "wood-learn/backend/internal/app/knowledge"
	quizapp "wood-learn/backend/internal/app/quiz"
	"wood-learn/backend/internal/infra/database"
	knowledgedomain "wood-learn/backend/internal/module/knowledge"
	knowledgerepo "wood-learn/backend/internal/module/knowledge/repo"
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

type testQueryEmbedder struct{}

func (testQueryEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	rows := make([][]float32, len(texts))
	for i, text := range texts {
		if text == "fail-batch" {
			return nil, errors.New("model unavailable")
		}
		v := make([]float32, knowledgedomain.EmbeddingDimensions)
		if text == "first" {
			v[0] = 1
		} else {
			v[1] = 1
		}
		rows[i] = v
	}
	return rows, nil
}
func (testQueryEmbedder) Fingerprint() string { return strings.Repeat("a", 64) }

type testDocumentParser struct {
	calls int
}

func (p *testDocumentParser) Text(_ context.Context, _ string, payload []byte) (string, error) {
	p.calls++
	return string(payload), nil
}

type failFirstIndexPublication struct {
	*knowledgerepo.KnowledgeRepository
	attempts   chan knowledgedomain.EmbeddingJob
	documentID string
	failed     bool
}

func (j *failFirstIndexPublication) FinishEmbedding(ctx context.Context, job knowledgedomain.EmbeddingJob, status string, failures int, retryAt time.Time) (bool, error) {
	if status == knowledgedomain.Ready {
		select {
		case j.attempts <- job:
		case <-ctx.Done():
			return false, ctx.Err()
		}
		if job.DocumentID == j.documentID && !j.failed {
			j.failed = true
			return false, errors.New("interrupted before publication")
		}
	}
	return j.KnowledgeRepository.FinishEmbedding(ctx, job, status, failures, retryAt)
}

// WOOD_TEST_POSTGRES_DSN must point to a disposable Postgres database.
func TestPostgresTransactions(t *testing.T) {
	dsn := os.Getenv("WOOD_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("WOOD_TEST_POSTGRES_DSN is not set")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	open := func() *database.Postgres {
		t.Helper()
		client, err := database.OpenPostgres(ctx, dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(client.Close)
		return client
	}
	db := open()
	engine, err := postgresql.NewPostgresEngine(ctx, postgresql.WithPool(db.Pool))
	if err != nil {
		t.Fatal(err)
	}
	plugin := &postgresql.Postgres{Engine: engine}
	runtime := genkit.Init(ctx, genkit.WithPlugins(plugin))
	store, retriever, err := knowledgeapp.DefineRetriever(ctx, runtime, plugin, testQueryEmbedder{})
	if err != nil {
		t.Fatal(err)
	}
	tx, other := database.NewManager(db.Client), database.NewManager(open().Client)
	users := userrepo.NewUserRepository(tx)
	quizzes := quizrepo.NewQuizRepository(tx)
	documents := knowledgerepo.NewKnowledgeRepository(tx)
	knowledge := knowledgeapp.NewService(documents, tx, users, quizzes, 2, nil, 0, nil)
	quota := quizapp.NewImageQuota(quizzes, tx, users)

	t.Run("embedding leases and document deletion", func(t *testing.T) {
		owner, err := users.FindOrCreateUser(ctx, user.WeChatIdentity{AppID: "test", OpenID: uuid.NewString()})
		if err != nil {
			t.Fatal(err)
		}
		doc, err := knowledge.Upload(ctx, owner, "embedding.txt", []byte("example"))
		if err != nil {
			t.Fatal(err)
		}
		fingerprint := strings.Repeat("a", 64)
		if job, err := documents.ClaimEmbedding(ctx, "", fingerprint, time.Minute); err != nil || job != nil {
			t.Fatalf("unparsed document claimed: %+v, err = %v", job, err)
		}
		parse, err := documents.ClaimDocument(ctx, time.Minute)
		if err != nil || parse == nil || parse.ID != doc.ID {
			t.Fatalf("unexpected parse job: %+v, err = %v", parse, err)
		}
		if saved, err := documents.FinishDocument(ctx, *parse, []string{"example"}, ""); err != nil || !saved {
			t.Fatalf("save parsed chunks: saved = %t, err = %v", saved, err)
		}

		if _, err := db.Client.KnowledgeDocument.UpdateOneID(doc.ID).
			SetStatus("ready").SetEmbeddingStatus("ready").SetEmbeddingFingerprint(fingerprint).Save(ctx); err != nil {
			t.Fatal(err)
		}
		legacy, err := documents.OwnedDocument(ctx, owner, doc.ID)
		if err != nil || legacy == nil || legacy.Status != knowledgedomain.Processing {
			t.Fatalf("legacy document without published index = %+v, err = %v", legacy, err)
		}
		otherDocuments := knowledgerepo.NewKnowledgeRepository(other)
		var claims sync.WaitGroup
		var jobs [2]*knowledgedomain.EmbeddingJob
		var claimErrors [2]error
		for i, repo := range []*knowledgerepo.KnowledgeRepository{documents, otherDocuments} {
			claims.Go(func() {
				jobs[i], claimErrors[i] = repo.ClaimEmbedding(ctx, doc.ID, fingerprint, time.Minute)
			})
		}
		claims.Wait()
		if claimErrors[0] != nil || claimErrors[1] != nil || (jobs[0] == nil) == (jobs[1] == nil) {
			t.Fatalf("want one embedding lease, got %v, errors %v", jobs, claimErrors)
		}
		job := jobs[0]
		if job == nil {
			job = jobs[1]
		}
		if job.DocumentID != doc.ID || job.OwnerID != owner || !reflect.DeepEqual(job.Chunks, []string{"example"}) {
			t.Fatalf("unexpected embedding job: %+v", job)
		}
		if ok, err := documents.FinishEmbedding(ctx, *job, knowledgedomain.Pending, 1, time.Now().Add(time.Minute)); err != nil || !ok {
			t.Fatalf("schedule retry: updated = %v, err = %v", ok, err)
		}
		if retry, err := otherDocuments.ClaimEmbedding(ctx, doc.ID, fingerprint, time.Minute); err != nil || retry != nil {
			t.Fatalf("retry claimed early: %+v, err = %v", retry, err)
		}
		newFingerprint := strings.Repeat("b", 64)
		newJob, err := otherDocuments.ClaimEmbedding(ctx, doc.ID, newFingerprint, time.Minute)
		if err != nil || newJob == nil || newJob.DocumentID != doc.ID || newJob.Failures != 0 {
			t.Fatalf("new model job = %+v, err = %v", newJob, err)
		}
		if ok, err := documents.FinishEmbedding(ctx, *job, knowledgedomain.Ready, 0, time.Time{}); err != nil || ok {
			t.Fatalf("old lease published: updated = %v, err = %v", ok, err)
		}

		if err := knowledge.Delete(ctx, owner, doc.ID); err != nil {
			t.Fatal(err)
		}
		if err := store.IndexDocument(ctx, *newJob); err == nil {
			t.Fatal("late write succeeded after deletion")
		}
		if ok, err := otherDocuments.FinishEmbedding(ctx, *newJob, knowledgedomain.Ready, 0, time.Time{}); err != nil || ok {
			t.Fatalf("deleted document published: updated = %v, err = %v", ok, err)
		}
	})

	t.Run("document worker indexes immediately and retries only saved chunks", func(t *testing.T) {
		owner, err := users.FindOrCreateUser(ctx, user.WeChatIdentity{AppID: "test", OpenID: uuid.NewString()})
		if err != nil {
			t.Fatal(err)
		}
		older, err := knowledge.Upload(ctx, owner, "older.txt", []byte("older"))
		if err != nil {
			t.Fatal(err)
		}
		parse, err := documents.ClaimDocument(ctx, time.Minute)
		if err != nil || parse == nil || parse.ID != older.ID {
			t.Fatalf("unexpected parse job: %+v, err = %v", parse, err)
		}
		if saved, err := documents.FinishDocument(ctx, *parse, []string{"older"}, ""); err != nil || !saved {
			t.Fatalf("save older chunks: saved = %t, err = %v", saved, err)
		}

		// 已有片段的旧文档排在索引队列前面，新文档仍应在切片后立即向量化。
		const chunkCount = 23
		doc, err := knowledge.Upload(ctx, owner, "atomic.txt", []byte(strings.Repeat("x", 15200)))
		if err != nil {
			t.Fatal(err)
		}
		quiz := quizapp.NewService(quizzes, nil, tx, documents, nil)
		req := quizdomain.Request{Topic: "example", QuestionCount: 3, DocumentID: doc.ID}
		requireUnavailable := func() {
			t.Helper()
			_, err := quiz.CreateTask(ctx, owner, req)
			var businessError *response.BizError
			if !errors.As(err, &businessError) || businessError.HTTPCode() != 409 {
				t.Fatalf("created quiz before index publication: %v", err)
			}
		}
		requireUnavailable()

		attempts := make(chan knowledgedomain.EmbeddingJob, 3)
		jobs := &failFirstIndexPublication{KnowledgeRepository: documents, attempts: attempts, documentID: doc.ID}
		parser := &testDocumentParser{}
		worker := knowledgeapp.NewWorker(jobs, parser, store, time.Second, time.Second,
			slog.New(slog.NewTextHandler(io.Discard, nil)))
		workerCtx, stop := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			worker.Run(workerCtx)
		}()
		defer func() { stop(); <-done }()

		waitStatus := func(status string) {
			t.Helper()
			deadline := time.Now().Add(8 * time.Second)
			for time.Now().Before(deadline) {
				current, err := documents.OwnedDocument(ctx, owner, doc.ID)
				if err != nil {
					t.Fatal(err)
				}
				if current != nil && current.EmbeddingFingerprint == store.Fingerprint() && current.EmbeddingStatus == status {
					return
				}
				time.Sleep(20 * time.Millisecond)
			}
			t.Fatalf("timed out waiting for embedding status %q", status)
		}
		countRows := func(expected int) {
			t.Helper()
			count, err := tx.Cli(ctx).DocumentEmbedding.Query().Where(documentembedding.DocumentIDEQ(doc.ID)).Count(ctx)
			if err != nil || count != expected {
				t.Fatalf("embedding rows = %d, want %d, err = %v", count, expected, err)
			}
		}

		waitStatus(knowledgedomain.Pending)
		countRows(chunkCount)
		pending, err := documents.OwnedDocument(ctx, owner, doc.ID)
		if err != nil || pending == nil || pending.Status != knowledgedomain.Processing ||
			pending.ChunkCount != chunkCount || pending.PublishedIndexRunID != "" {
			t.Fatalf("unpublished run visible: %v, %v", pending, err)
		}
		requireUnavailable()
		waitStatus(knowledgedomain.Ready)
		current, err := knowledge.ReadyDocument(ctx, owner, doc.ID)
		if err != nil {
			t.Fatal(err)
		}
		hits, err := retriever.Retrieve(ctx, owner, "theme", current, 50)
		if err != nil || len(hits) != chunkCount {
			t.Fatalf("published hits=%d err=%v", len(hits), err)
		}
		for i, wantID := range []string{doc.ID, older.ID, doc.ID} {
			select {
			case attempt := <-attempts:
				if attempt.DocumentID != wantID {
					t.Fatalf("attempt %d indexed document %s, want %s", i+1, attempt.DocumentID, wantID)
				}
				if wantID == doc.ID && !reflect.DeepEqual(attempt.Chunks, pending.Chunks) {
					t.Fatalf("attempt %d did not index the previously saved chunks", i+1)
				}
			default:
				t.Fatal("missing indexing attempt")
			}
		}
		if _, err := quiz.CreateTask(ctx, owner, req); err != nil {
			t.Fatalf("published index could not be used for a quiz: %v", err)
		}
		stop()
		<-done
		if parser.calls != 1 {
			t.Fatalf("parser called %d times, want one call", parser.calls)
		}
		if err := knowledge.Delete(ctx, owner, older.ID); err != nil {
			t.Fatal(err)
		}
		newModel, err := documents.ClaimEmbedding(ctx, doc.ID, strings.Repeat("c", 64), time.Minute)
		if err != nil || newModel == nil {
			t.Fatalf("model change did not schedule rebuild: %+v, err = %v", newModel, err)
		}
		requireUnavailable()
		if ok, err := documents.FinishEmbedding(ctx, *newModel, knowledgedomain.Failed, 3, time.Time{}); err != nil || !ok {
			t.Fatalf("record terminal index failure: updated = %t, err = %v", ok, err)
		}
		failed, err := documents.OwnedDocument(ctx, owner, doc.ID)
		if err != nil || failed == nil || failed.Status != knowledgedomain.Failed || failed.Error == "" {
			t.Fatalf("terminal index failure = %+v, err = %v", failed, err)
		}
		requireUnavailable()
		// 本用例仅检查任务提交。删除前结束已创建的测验任务。
		task, err := quizzes.ClaimTask(ctx, time.Minute)
		if err != nil || task == nil {
			t.Fatalf("claim accepted task: %+v, err = %v", task, err)
		}
		task.Status = quizdomain.Failed
		if err := quizzes.FinishTask(ctx, *task); err != nil {
			t.Fatal(err)
		}
		if err := knowledge.Delete(ctx, owner, doc.ID); err != nil {
			t.Fatal(err)
		}
		countRows(0)
	})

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
			if saved, err := documents.FinishDocument(ctx, *job, []string{"reference"}, ""); err != nil || !saved {
				t.Fatalf("save fixture chunks: saved = %t, err = %v", saved, err)
			}
			indexJob, err := documents.ClaimEmbedding(ctx, doc.ID, store.Fingerprint(), time.Minute)
			if err != nil || indexJob == nil || indexJob.DocumentID != doc.ID {
				t.Fatalf("claim index = %v, error = %v, want document %s", indexJob, err, doc.ID)
			}
			if err := store.IndexDocument(ctx, *indexJob); err != nil {
				t.Fatal(err)
			}
			if published, err := documents.FinishEmbedding(ctx, *indexJob, knowledgedomain.Ready, 0, time.Time{}); err != nil || !published {
				t.Fatalf("publish fixture index: published = %t, err = %v", published, err)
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
		parse, err := documents.ClaimDocument(ctx, time.Minute)
		if err != nil || parse == nil || parse.ID != doc.ID {
			t.Fatalf("claim ranking document: %+v, err = %v", parse, err)
		}
		if saved, err := documents.FinishDocument(ctx, *parse, []string{"first", "second"}, ""); err != nil || !saved {
			t.Fatalf("save ranking document: saved=%t, err=%v", saved, err)
		}
		job, err := documents.ClaimEmbedding(ctx, doc.ID, store.Fingerprint(), time.Minute)
		if err != nil || job == nil {
			t.Fatalf("claim ranking index: %+v, err=%v", job, err)
		}
		// 第二批失败时，第一批的向量也不能写入。
		bad := *job
		bad.Chunks = append(make([]string, 10), "fail-batch")
		if err := store.IndexDocument(ctx, bad); err == nil {
			t.Fatal("expected embedding failure")
		}
		count, err := tx.Cli(ctx).DocumentEmbedding.Query().Where(documentembedding.DocumentIDEQ(doc.ID)).Count(ctx)
		if err != nil || count != 0 {
			t.Fatalf("partial write: count=%d err=%v", count, err)
		}
		if err := store.IndexDocument(ctx, *job); err != nil {
			t.Fatal(err)
		}
		decoy := *job
		decoy.RunID = uuid.NewString()
		decoy.Chunks = []string{"excluded"}
		if err := store.IndexDocument(ctx, decoy); err != nil {
			t.Fatal(err)
		}
		if published, err := documents.FinishEmbedding(ctx, *job, knowledgedomain.Ready, 0, time.Time{}); err != nil || !published {
			t.Fatalf("publish ranking index: published=%t, err=%v", published, err)
		}
		ready, err := knowledge.ReadyDocument(ctx, owner, doc.ID)
		if err != nil {
			t.Fatal(err)
		}
		chunks, err := retriever.Retrieve(ctx, owner, "theme", ready, 2)
		if err != nil || !reflect.DeepEqual(chunks, []string{"second", "first"}) {
			t.Fatalf("ranking = %v, err = %v", chunks, err)
		}
		chunks, err = retriever.Retrieve(ctx, uuid.NewString(), "theme", ready, 2)
		if err == nil || len(chunks) != 0 {
			t.Fatalf("foreign ranking = %v, err = %v", chunks, err)
		}
		_, err = genkit.Retrieve(ctx, runtime, ai.WithTextDocs("theme"),
			ai.WithRetriever(postgresql.Retriever(runtime, documentembedding.Table)))
		if err == nil || !strings.Contains(err.Error(), "requires a trusted document scope") {
			t.Fatalf("unscoped retrieval error = %v", err)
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
