package knowledge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"

	domain "wood-learn/backend/internal/module/knowledge"
	"wood-learn/backend/internal/pkg/pool"
	"wood-learn/backend/internal/port"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"
	"github.com/firebase/genkit/go/plugins/postgresql"
	"github.com/google/uuid"
)

type documentEmbeddingKey struct{}

const tableName = "document_chunk_vectors"
const embeddingBatchSize = 10
const embeddingConcurrency = 3

// Retriever 将文档检索请求转换成 Genkit PostgreSQL 插件调用。
type Retriever struct {
	runtime     *genkit.Genkit
	retriever   ai.Retriever
	fingerprint string
}

type Indexer struct {
	store       *postgresql.DocStore
	fingerprint string
}

// DefineRetriever 为索引生成和查询注册同一个 Genkit Embedder，并接入 PostgreSQL 检索器。
func DefineRetriever(ctx context.Context, runtime *genkit.Genkit, postgres *postgresql.Postgres, embedder port.Embedder) (*Indexer, *Retriever, error) {
	var schema string
	if err := postgres.Engine.Pool.QueryRow(ctx, "SELECT current_schema()").Scan(&schema); err != nil {
		return nil, nil, fmt.Errorf("resolve document search schema: %w", err)
	}
	// 插件将 schema 名写入 SQL 标识符和字符串，不能包含引号或转义符。
	if strings.ContainsAny(schema, "\\\"'") {
		return nil, nil, errors.New("unsupported schema name for document search")
	}

	action := defineEmbedder(runtime, embedder)
	// 同一次注册返回同一张物理表的写入和检索入口。
	docStore, retriever, err := postgresql.DefineRetriever(ctx, runtime, postgres, &postgresql.Config{
		SchemaName:         schema,
		TableName:          tableName,
		IDColumn:           "id",
		MetadataColumns:    []string{"owner_id", "document_id", "fingerprint", "index_run_id", "position"},
		MetadataJSONColumn: "metadata",
		Embedder:           action,
	})

	if err != nil {
		return nil, nil, fmt.Errorf("register document retriever: %w", err)
	}
	return &Indexer{store: docStore, fingerprint: embedder.Fingerprint()},
		&Retriever{runtime: runtime, retriever: retriever, fingerprint: embedder.Fingerprint()}, nil
}

func (i *Indexer) Fingerprint() string {
	return i.fingerprint
}

// IndexDocument 为每个原文片段标注本轮归属，整篇交给插件一次写入。
func (i *Indexer) IndexDocument(ctx context.Context, job domain.EmbeddingJob) error {
	if len(job.Chunks) == 0 {
		return errors.New("document has no chunks to index")
	}
	docs := make([]*ai.Document, len(job.Chunks))
	for pos, text := range job.Chunks {
		docs[pos] = ai.DocumentFromText(text, map[string]any{
			"owner_id":     job.OwnerID,
			"document_id":  job.DocumentID,
			"index_run_id": job.RunID,
			"fingerprint":  job.Fingerprint,
			"position":     pos,
		})
	}
	return i.store.Index(context.WithValue(ctx, documentEmbeddingKey{}, true), docs)
}

// Retrieve 在指定用户、文档和模型指纹的范围内返回按相似度排序的原文。
func (r *Retriever) Retrieve(ctx context.Context, ownerID, topic string, doc *domain.Document, limit int) ([]string, error) {
	if len(doc.Chunks) == 0 || limit <= 0 {
		return nil, errors.New("semantic retrieval requires chunks and a positive limit")
	}
	// 如果当前使用的向量模型和目标文档当初使用的不一致需要考虑重新处理
	fingerprint := r.Fingerprint()
	if doc.PublishedIndexRunID == "" || doc.EmbeddingFingerprint != fingerprint || doc.Status != domain.Ready {
		return nil, errors.New("document embedding index is not ready")
	}

	limit = min(limit, len(doc.Chunks))
	filter, err := documentRetrievalFilter(ownerID, doc.ID, fingerprint, doc.PublishedIndexRunID)
	if err != nil {
		return nil, err
	}

	ctx = context.WithValue(ctx, documentEmbeddingKey{}, true)
	result, err := genkit.Retrieve(ctx,
		r.runtime,
		ai.WithRetriever(r.retriever),
		ai.WithTextDocs(topic),
		ai.WithConfig(&postgresql.RetrieverOptions{Filter: filter, K: limit}))
	if err != nil {
		return nil, err
	}
	chunks := make([]string, 0, len(result.Documents))
	for _, document := range result.Documents {
		if document == nil || len(document.Content) != 1 || document.Content[0] == nil || !document.Content[0].IsText() {
			return nil, errors.New("invalid document retrieval result")
		}
		chunks = append(chunks, document.Content[0].Text)
	}

	if len(chunks) != limit {
		return nil, errors.New("incomplete semantic search result")
	}

	return chunks, nil
}

// 获取当前使用的向量模型指纹
func (r *Retriever) Fingerprint() string {
	return r.fingerprint
}

// 处理向量模型请求
func defineEmbedder(runtime *genkit.Genkit, embedder port.Embedder) *ai.EmbedderAction {
	return genkit.DefineEmbedderAction(runtime, "knowledge/embedding", nil,
		func(ctx context.Context, req *ai.EmbedRequest, _ any) (*ai.EmbedResponse, error) {
			if allowed, _ := ctx.Value(documentEmbeddingKey{}).(bool); !allowed {
				return nil, errors.New("private document embedding requires a trusted document scope")
			}
			if len(req.Input) == 0 {
				return nil, errors.New("invalid document embedding batch size")
			}
			inputs := make([]string, len(req.Input))
			for i, doc := range req.Input {
				if doc == nil || len(doc.Content) != 1 || doc.Content[0] == nil || !doc.Content[0].IsText() {
					return nil, errors.New("document embedding requires one text part per input")
				}
				inputs[i] = doc.Content[0].Text
			}
			response := &ai.EmbedResponse{Embeddings: make([]*ai.Embedding, 0, len(inputs))}
			// 按批次并发进行向量请求
			p := pool.NewPool[[][]float32](ctx, embeddingConcurrency, embeddingConcurrency)
			defer p.Stop()
			for startIndex := 0; startIndex < len(inputs); startIndex += embeddingBatchSize {
				batch := inputs[startIndex:min(startIndex+embeddingBatchSize, len(inputs))]

				err := p.AddTask(strconv.Itoa(startIndex), func(ctx context.Context) ([][]float32, error) {
					vectors, err := embedder.Embed(ctx, batch)
					if err != nil {
						return nil, err
					}
					if len(vectors) != len(batch) {
						return nil, fmt.Errorf("embedding batch at %d returned %d vectors for %d inputs", startIndex, len(vectors), len(batch))
					}
					for offset, vector := range vectors {
						if len(vector) != domain.EmbeddingDimensions {
							return nil, fmt.Errorf("embedding at %d has %d dimensions, want %d", startIndex+offset, len(vector), domain.EmbeddingDimensions)
						}
					}
					return vectors, nil
				})

				if err != nil {
					return nil, err
				}
			}

			results := p.CollectResults()
			// 任务池按提交顺序返回批次，逐批追加即可保持原始切片顺序。
			for _, result := range results {
				if result.Error != nil {
					return nil, result.Error
				}

				for _, vector := range *result.Value {
					response.Embeddings = append(response.Embeddings, &ai.Embedding{
						Embedding: vector,
					})
				}
			}
			return response, nil
		})
}

// 插件接收 SQL 过滤表达式，因此只拼接可规范化的 UUID 和十六进制模型指纹。
func documentRetrievalFilter(ownerID, documentID, fingerprint, runID string) (string, error) {
	owner, ownerErr := uuid.Parse(ownerID)
	document, documentErr := uuid.Parse(documentID)
	run, runErr := uuid.Parse(runID)
	digest, digestErr := hex.DecodeString(fingerprint)
	if runErr != nil || ownerErr != nil || documentErr != nil || digestErr != nil || len(digest) != sha256.Size {
		return "", errors.New("invalid document retrieval scope")
	}
	return fmt.Sprintf("owner_id = '%s' AND document_id = '%s' AND fingerprint = '%s' AND index_run_id = '%s'", owner, document, fingerprint, run), nil
}
