package knowledge

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"
	"github.com/firebase/genkit/go/plugins/postgresql"

	domain "wood-learn/backend/internal/module/knowledge"
)

func TestReferencesUseSemanticRankingWithKeywordFallback(t *testing.T) {
	const ownerID = "11111111-1111-4111-8111-111111111111"
	const documentID = "22222222-2222-4222-8222-222222222222"
	const runID = "33333333-3333-4333-8333-333333333333"
	fingerprint := strings.Repeat("a", 64)
	doc := &domain.Document{ID: documentID, FileName: "commute.txt",
		Chunks: []string{"commuting surveys", "cycling cuts carbon emissions", "motorways"}}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	for _, test := range []struct {
		name             string
		indexStatus      string
		indexFingerprint string
		hits             []string
		err              error
		want             []string
	}{
		{"semantic ranking", domain.Ready, fingerprint, []string{"stored first", "stored second", "stored third"}, nil, []string{"stored first", "stored second", "stored third"}},
		{"keyword fallback", domain.Ready, fingerprint, nil, errors.New("embedding upstream unavailable"), []string{doc.Chunks[0]}},
		{"incomplete result falls back", domain.Ready, fingerprint, []string{"only one hit"}, nil, []string{doc.Chunks[0]}},
		{"pending index falls back", domain.Pending, fingerprint, nil, nil, []string{doc.Chunks[0]}},
		{"old index falls back", domain.Ready, "old-model", nil, nil, []string{doc.Chunks[0]}},
	} {
		t.Run(test.name, func(t *testing.T) {
			doc := *doc
			doc.PublishedIndexRunID = runID
			doc.EmbeddingStatus = test.indexStatus
			doc.EmbeddingFingerprint = test.indexFingerprint
			called := false
			runtime := genkit.Init(t.Context())
			action := genkit.DefineRetrieverAction(runtime, "test/document", nil,
				func(_ context.Context, req *ai.RetrieverRequest, options *postgresql.RetrieverOptions) (*ai.RetrieverResponse, error) {
					called = true
					wantFilter := "owner_id = '" + ownerID + "' AND document_id = '" + documentID + "' AND fingerprint = '" + fingerprint + "' AND index_run_id = '" + runID + "'"
					if options.K != len(doc.Chunks) || options.Filter != wantFilter || req.Query.Content[0].Text != "commuting" {
						t.Errorf("unexpected retrieval request: %+v, options %+v", req, options)
					}
					if test.err != nil {
						return nil, test.err
					}
					docs := make([]*ai.Document, len(test.hits))
					for i, hit := range test.hits {
						docs[i] = ai.DocumentFromText(hit, nil)
					}
					return &ai.RetrieverResponse{Documents: docs}, nil
				})
			retriever := &Retriever{runtime: runtime, retriever: action, fingerprint: fingerprint}

			service := NewService(nil, nil, nil, nil, 10, retriever, time.Second, log)
			got, source := service.References(t.Context(), ownerID, &doc, "commuting")
			if called != (doc.EmbeddingStatus == domain.Ready && doc.EmbeddingFingerprint == fingerprint) {
				t.Errorf("retrieval called = %t for index status %q and fingerprint %q", called, doc.EmbeddingStatus, doc.EmbeddingFingerprint)
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("references = %v, want %v", got, test.want)
			}
			wantSource := domain.Source{DocumentID: doc.ID, FileName: doc.FileName, ChunkCount: len(test.want)}
			if *source != wantSource {
				t.Fatalf("source = %+v, want %+v", *source, wantSource)
			}
		})
	}
}
