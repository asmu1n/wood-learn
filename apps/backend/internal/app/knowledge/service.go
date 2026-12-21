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
	quizdomain "wood-learn/backend/internal/module/quiz"
	userdomain "wood-learn/backend/internal/module/user"
	"wood-learn/backend/internal/pkg/response"
	"wood-learn/backend/internal/port"
)

type Service struct {
	parser           port.Parser
	parseTimeout     time.Duration
	repo             domain.Repository
	tx               port.TxManager
	userrepo         userdomain.Repository
	quizrepo         quizdomain.Repository
	maxDocuments     int
	retriever        *Retriever
	retrievalTimeout time.Duration
	log              *slog.Logger
}

const referenceLimit = 4

func NewService(repo domain.Repository, tx port.TxManager, userrepo userdomain.Repository,
	quizrepo quizdomain.Repository,
	parser port.Parser, parseTimeout time.Duration, maxDocuments int, retriever *Retriever, timeout time.Duration, log *slog.Logger,
) *Service {
	return &Service{
		parser: parser, parseTimeout: parseTimeout, repo: repo, tx: tx, userrepo: userrepo, quizrepo: quizrepo, maxDocuments: maxDocuments,
		retriever: retriever, retrievalTimeout: timeout, log: log,
	}
}

func (s *Service) RetrievalTimeout() time.Duration {
	return s.retrievalTimeout
}

// Upload 先解析切片，再在同一事务里检查用户额度并保存待索引文档。
func (s *Service) Upload(ctx context.Context, ownerID, name string, data []byte) (*domain.Document, error) {
	name = strings.TrimSpace(path.Base(strings.ReplaceAll(name, "\\", "/")))
	kind := strings.TrimPrefix(strings.ToLower(path.Ext(name)), ".")
	switch kind {
	case "txt", "md", "docx":
	default:
		return nil, response.NewBizErrorWithDetail(response.ParamsError, "文档仅支持 TXT、Markdown 和 DOCX")
	}
	if len(name) > 255 || !utf8.ValidString(name) || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return nil, response.NewBizErrorWithDetail(response.ParamsError, "文档文件名无效或超过 255 字节")
	}
	if len(data) == 0 || len(data) > domain.MaxBytes {
		return nil, response.NewBizErrorWithDetail(response.ParamsError, "文档大小必须大于 0 且不超过 10 MiB")
	}
	parseCtx, cancel := context.WithTimeout(ctx, s.parseTimeout)
	text, parseErr := s.parser.Text(parseCtx, kind, data)
	chunks := split(text)
	deadlineErr := parseCtx.Err()
	cancel()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if deadlineErr != nil {
		return nil, response.NewBizErrorWithDetail(response.ParamsError, "文档解析超时")
	}
	if parseErr != nil {
		return nil, response.NewBizErrorWithDetail(response.ParamsError, parseErr.Error())
	}
	if len(chunks) == 0 || strings.ContainsRune(text, 0) {
		return nil, response.NewBizErrorWithDetail(response.ParamsError, "文档为空或包含无效文本")
	}
	var doc *domain.Document
	err := s.tx.WithinTx(ctx, port.WriteTx, func(ctx context.Context) error {
		if err := s.userrepo.LockOwner(ctx, ownerID); err != nil {
			return err
		}
		count, err := s.repo.CountDocuments(ctx, ownerID)
		if err != nil {
			return err
		}
		if count >= s.maxDocuments {
			return domain.ErrDocumentLimit
		}
		doc, err = s.repo.CreateDocument(ctx, ownerID, name, kind, len(data), chunks)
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

// 检验是否持有该文档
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
		return nil, response.NewBizErrorWithDetail(response.ParamsError, "page 必须介于 1 和 1000000 之间，pageSize 必须介于 1 和 50 之间")
	}
	return s.repo.ListDocuments(ctx, ownerID, page, pageSize)
}

// Delete 与 CreateTask 锁定同一篇文档，持锁期间检查活跃任务并删除文档。
func (s *Service) Delete(ctx context.Context, ownerID, id string) error {
	err := s.tx.WithinTx(ctx, port.WriteTx, func(ctx context.Context) error {
		// 先锁住目标文档，同时检查是否有出题任务依赖该文档
		err := s.repo.LockDocument(ctx, ownerID, id)
		if err != nil {
			return err
		}
		active, err := s.quizrepo.HasActiveDocumentTask(ctx, ownerID, id)
		if err != nil {
			return err
		}
		if active {
			return domain.ErrDocumentInUse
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

// ReadyDocument 读取已发布向量索引的文档，供出题 worker 使用。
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

// References 在选定的文档内优先使用向量检索，检索不可用时按词项匹配。
func (s *Service) References(ctx context.Context, ownerID string, doc *domain.Document, topic string) ([]string, *domain.Source) {
	searchCtx, cancel := context.WithTimeout(ctx, s.retrievalTimeout)
	defer cancel()

	chunks, err := s.retriever.Retrieve(searchCtx, ownerID, topic, doc, referenceLimit)
	if err == nil {
		s.log.InfoContext(ctx, "retrieved semantic document references", "event", "knowledge.semantic_retrieved", "chunk_count", len(chunks))
		return chunks, &domain.Source{DocumentID: doc.ID, FileName: doc.FileName, ChunkCount: len(chunks)}
	}
	if ctx.Err() == nil {
		s.log.WarnContext(ctx, "semantic retrieval fell back to keyword ranking", "event", "knowledge.semantic_fallback", "error", err)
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

func split(text string) []string {
	const size, overlap = 800, 120
	normalized := []rune(strings.Join(strings.Fields(text), " "))
	var chunks []string
	for start := 0; start < len(normalized); start += size - overlap {
		end := min(start+size, len(normalized))
		chunks = append(chunks, string(normalized[start:end]))
		if end == len(normalized) {
			break
		}
	}
	return chunks
}

// RetryIndex 重新开放已耗尽重试次数的文档，仍使用上传时保存的切片。
func (s *Service) RetryIndex(ctx context.Context, ownerID, id string) error {
	updated, err := s.repo.RetryIndex(ctx, ownerID, id)
	if err != nil || updated {
		return err
	}
	if _, err := s.Document(ctx, ownerID, id); err != nil {
		return err
	}
	return response.NewBizErrorWithDetail(response.Conflict, "文档当前无需手动重试")
}
