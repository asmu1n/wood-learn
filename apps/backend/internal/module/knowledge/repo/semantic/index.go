package semantic

import (
	"context"

	entsql "entgo.io/ent/dialect/sql"
	"github.com/pgvector/pgvector-go"

	"wood-learn/backend/ent"
	"wood-learn/backend/ent/documentembedding"
	"wood-learn/backend/ent/knowledgedocument"
	"wood-learn/backend/internal/infra/database"
	"wood-learn/backend/internal/module/knowledge"
)

type Index struct {
	db database.Clients
}

func New(db database.Clients) *Index {
	return &Index{db: db}
}

func (i *Index) query(ctx context.Context, ownerID, documentID, fingerprint string) *ent.DocumentEmbeddingQuery {
	return i.db.Cli(ctx).DocumentEmbedding.Query().Where(
		documentembedding.DocumentIDEQ(documentID),
		documentembedding.FingerprintEQ(fingerprint),
		documentembedding.HasDocumentWith(knowledgedocument.OwnerIDEQ(ownerID)),
	)
}

func (i *Index) Positions(ctx context.Context, ownerID, documentID, fingerprint string) ([]int, error) {
	return i.query(ctx, ownerID, documentID, fingerprint).
		Select(documentembedding.FieldPosition).Ints(ctx)
}

func (i *Index) Save(ctx context.Context, ownerID, documentID, fingerprint string, embeddings []knowledge.ChunkEmbedding) error {
	db := i.db.Cli(ctx)
	// Ownership and document identity are immutable. The foreign key guards concurrent deletion.
	owned, err := db.KnowledgeDocument.Query().
		Where(knowledgedocument.IDEQ(documentID), knowledgedocument.OwnerIDEQ(ownerID)).Exist(ctx)
	if err != nil {
		return err
	}
	if !owned {
		return knowledge.ErrDocumentMissing
	}
	creates := make([]*ent.DocumentEmbeddingCreate, 0, len(embeddings))
	for _, item := range embeddings {
		creates = append(creates, db.DocumentEmbedding.Create().
			SetDocumentID(documentID).SetFingerprint(fingerprint).
			SetPosition(item.Position).SetEmbedding(pgvector.NewVector(item.Values)))
	}
	return db.DocumentEmbedding.CreateBulk(creates...).
		OnConflict(entsql.ConflictColumns(documentembedding.FieldDocumentID, documentembedding.FieldFingerprint,
			documentembedding.FieldPosition), entsql.DoNothing()).Exec(ctx)
}

func (i *Index) Nearest(ctx context.Context, ownerID, documentID, fingerprint string, vector []float32, limit int) ([]int, error) {
	return i.query(ctx, ownerID, documentID, fingerprint).
		Order(func(s *entsql.Selector) {
			s.OrderExpr(entsql.ExprFunc(func(b *entsql.Builder) {
				b.Ident(s.C(documentembedding.FieldEmbedding)).WriteString(" <=> ").Arg(pgvector.NewVector(vector).String()).WriteString("::vector")
			}))
		}, documentembedding.ByPosition()).
		Limit(limit).Select(documentembedding.FieldPosition).Ints(ctx)
}
