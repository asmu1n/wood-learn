package pool

import (
	"context"
	"testing"
)

func TestCollectResultsInSubmissionOrder(t *testing.T) {
	p := NewPool[int](t.Context(), 2, 1)
	releaseFirst := make(chan struct{})
	for i, id := range []string{"first", "second", "third"} {
		if err := p.AddTask(id, func(context.Context) (int, error) {
			if i == 0 {
				<-releaseFirst
			}
			if i == 2 {
				close(releaseFirst)
			}
			return i, nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	results := p.CollectResults()
	if len(results) != 3 {
		t.Fatalf("got %d results, want 3", len(results))
	}
	for i, id := range []string{"first", "second", "third"} {
		if result := results[i]; result.ID != id || result.Error != nil || result.Value == nil || *result.Value != i {
			t.Fatalf("unexpected result at %d: %+v", i, result)
		}
	}
}
