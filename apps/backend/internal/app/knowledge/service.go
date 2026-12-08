package knowledge

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	domain "wood-learn/backend/internal/module/knowledge"
	"wood-learn/backend/internal/module/user"
	"wood-learn/backend/internal/pkg/response"
	"wood-learn/backend/internal/port"
)

type Service struct {
	repo             domain.Repository
	tx               port.TxManager
	owners           user.OwnerLocker
	tasks            ActiveDocumentTasks
	maxDocuments     int
	semantic         SemanticIndex
	retrievalTimeout time.Duration
	log              *slog.Logger
}

const referenceLimit = 4

type SemanticIndex interface {
	Search(ctx context.Context, ownerID, documentID, query string, chunks []string, limit int) ([]int, error)
	Delete(ctx context.Context, ownerID, documentID string) error
}

type ActiveDocumentTasks interface {
	HasActiveDocumentTask(ctx context.Context, ownerID, documentID string) (bool, error)
}

func NewService(repo domain.Repository, tx port.TxManager, owners user.OwnerLocker, tasks ActiveDocumentTasks,
	maxDocuments int, semantic SemanticIndex, timeout time.Duration, log *slog.Logger,
) *Service {
	return &Service{
		repo: repo, tx: tx, owners: owners, tasks: tasks, maxDocuments: maxDocuments,
		semantic: semantic, retrievalTimeout: timeout, log: log,
	}
}

func (s *Service) RetrievalTimeout() time.Duration {
	return s.retrievalTimeout
}

func (s *Service) Upload(ctx context.Context, ownerID, name string, data []byte) (*domain.Document, error) {
	name = strings.TrimSpace(path.Base(strings.ReplaceAll(name, "\\", "/")))
	kind := strings.TrimPrefix(strings.ToLower(path.Ext(name)), ".")
	switch kind {
	case "txt", "md", "pdf", "docx":
	default:
		return nil, invalid("文档仅支持 TXT、Markdown、DOCX 和 PDF")
	}
	if len(name) > 255 || !utf8.ValidString(name) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return nil, invalid("文档文件名无效或超过 255 字节")
	}
	if len(data) == 0 || len(data) > domain.MaxBytes {
		return nil, invalid("文档大小必须大于 0 且不超过 10 MiB")
	}
	var doc *domain.Document
	err := s.tx.WithinTx(ctx, port.WriteTx, func(ctx context.Context) error {
		if err := s.owners.LockOwner(ctx, ownerID); err != nil {
			return err
		}
		count, err := s.repo.CountDocuments(ctx, ownerID)
		if err != nil {
			return err
		}
		if count >= s.maxDocuments {
			return domain.ErrDocumentLimit
		}
		doc, err = s.repo.CreateDocument(ctx, ownerID, name, kind, data)
		return err
	})
	if errors.Is(err, domain.ErrDocumentLimit) {
		return nil, response.NewBizErrorWithDetail(response.Conflict, fmt.Sprintf("知识库最多保存 %d 篇文档，请先删除文档", s.maxDocuments))
	}
	if err != nil {
		return nil, err
	}
	return doc, nil
}

func (s *Service) Document(ctx context.Context, ownerID, id string) (*domain.Document, error) {
	doc, err := s.repo.OwnedDocument(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if doc == nil {
		return nil, response.NewBizError(response.NotFound)
	}
	return doc, nil
}

func (s *Service) List(ctx context.Context, ownerID string, page, pageSize int) ([]domain.Document, error) {
	if page < 1 || page > 1000000 || pageSize < 1 || pageSize > 50 {
		return nil, invalid("page 必须介于 1 和 1000000 之间，pageSize 必须介于 1 和 50 之间")
	}
	return s.repo.ListDocuments(ctx, ownerID, page, pageSize)
}

func (s *Service) Delete(ctx context.Context, ownerID, id string) error {
	// The Chroma call is part of the existing synchronous delete operation.
	err := s.tx.WithinTx(ctx, port.WriteTxOnce, func(ctx context.Context) error {
		if err := s.owners.LockOwner(ctx, ownerID); err != nil {
			return err
		}
		exists, err := s.repo.HasDocument(ctx, ownerID, id)
		if err != nil {
			return err
		}
		if !exists {
			return domain.ErrDocumentMissing
		}
		active, err := s.tasks.HasActiveDocumentTask(ctx, ownerID, id)
		if err != nil {
			return err
		}
		if active {
			return domain.ErrDocumentInUse
		}
		if s.semantic != nil {
			if err := s.deleteIndex(ctx, ownerID, id); err != nil {
				return err
			}
		}
		return s.repo.DeleteDocument(ctx, ownerID, id)
	})
	switch {
	case errors.Is(err, domain.ErrDocumentMissing):
		return response.NewBizError(response.NotFound)
	case errors.Is(err, domain.ErrDocumentInUse):
		return response.NewBizErrorWithDetail(response.Conflict, "文档正在用于出题，请等待任务结束")
	default:
		return err
	}
}

func (s *Service) deleteIndex(ctx context.Context, ownerID, id string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := s.semantic.Delete(ctx, ownerID, id); err != nil {
		s.log.WarnContext(ctx, "document index deletion failed", "event", "knowledge.index_delete_failed", "error", err)
		return response.NewBizErrorWithDetail(response.Unavailable, "文档索引暂不可用，请稍后重试删除")
	}
	return nil
}

func (s *Service) ReadyDocument(ctx context.Context, ownerID, id string) (*domain.Document, error) {
	doc, err := s.Document(ctx, ownerID, id)
	if err != nil {
		return nil, err
	}
	if doc.Status != domain.Ready {
		return nil, response.NewBizErrorWithDetail(response.Conflict, "文档尚未就绪")
	}
	return doc, nil
}

func (s *Service) References(ctx context.Context, ownerID string, doc *domain.Document, topic string) ([]string, *domain.Source) {
	if s.retrievalTimeout > 0 {
		searchCtx, cancel := context.WithTimeout(ctx, s.retrievalTimeout)
		positions, err := s.semantic.Search(searchCtx, ownerID, doc.ID, topic, doc.Chunks, referenceLimit)
		cancel()
		if err == nil {
			chunks := make([]string, 0, len(positions))
			for _, position := range positions {
				chunks = append(chunks, doc.Chunks[position])
			}
			s.log.InfoContext(ctx, "retrieved semantic document references", "event", "knowledge.semantic_retrieved", "chunk_count", len(chunks))
			return chunks, &domain.Source{DocumentID: doc.ID, FileName: doc.FileName, ChunkCount: len(chunks)}
		}
		if ctx.Err() == nil {
			s.log.WarnContext(ctx, "semantic retrieval fell back to keyword ranking", "event", "knowledge.semantic_fallback", "error", err)
		}
	}
	return keywordReferences(doc, topic)
}

func keywordReferences(doc *domain.Document, topic string) ([]string, *domain.Source) {
	words := terms(topic)
	type candidate struct {
		text  string
		score int
	}
	ranked := make([]candidate, 0, len(doc.Chunks))
	for _, chunk := range doc.Chunks {
		score := 0
		for term := range terms(chunk) {
			if words[term] {
				score++
			}
		}
		ranked = append(ranked, candidate{text: chunk, score: score})
	}
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].score > ranked[j].score })
	chunks := make([]string, 0, min(referenceLimit, len(ranked)))
	for _, candidate := range ranked[:min(referenceLimit, len(ranked))] {
		if ranked[0].score > 0 && candidate.score == 0 {
			break
		}
		chunks = append(chunks, candidate.text)
	}
	return chunks, &domain.Source{DocumentID: doc.ID, FileName: doc.FileName, ChunkCount: len(chunks)}
}

func terms(text string) map[string]bool {
	result := make(map[string]bool)
	var word strings.Builder
	var previousHan rune
	flush := func() {
		if word.Len() > 0 {
			result[word.String()] = true
			word.Reset()
		}
	}
	for _, r := range text {
		if unicode.Is(unicode.Han, r) {
			flush()
			result[string(r)] = true
			if previousHan != 0 {
				result[string([]rune{previousHan, r})] = true
			}
			previousHan = r
			continue
		}
		previousHan = 0
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			word.WriteRune(unicode.ToLower(r))
		} else {
			flush()
		}
	}
	flush()
	return result
}

func invalid(message string) error {
	return response.NewBizErrorWithDetail(response.ParamsError, message)
}
