package knowledge

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"testing"
	"time"

	domain "wood-learn/backend/internal/module/knowledge"
)

type testIndex struct {
	positions []int
	err       error
}

func (index testIndex) Search(_ context.Context, _, _, _ string, _ []string, _ int) ([]int, error) {
	return index.positions, index.err
}

func (index testIndex) Delete(_ context.Context, _, _ string) error {
	return nil
}

func TestReferencesUseSemanticRankingWithKeywordFallback(t *testing.T) {
	doc := &domain.Document{ID: "doc-1", FileName: "commute.txt",
		Chunks: []string{"commuting surveys", "cycling cuts carbon emissions", "motorways"}}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	for _, test := range []struct {
		name  string
		index testIndex
		want  []string
	}{
		{"semantic ranking", testIndex{positions: []int{1, 0}}, []string{doc.Chunks[1], doc.Chunks[0]}},
		{"keyword fallback", testIndex{err: errors.New("embedding upstream unavailable")}, []string{doc.Chunks[0]}},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := NewService(nil, nil, nil, nil, 10, test.index, time.Second, log)
			got, source := service.References(t.Context(), "owner-1", doc, "commuting")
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
