package llm_test

import (
	"context"
	"testing"

	"github.com/victorljii/vicruleforge/internal/llm"
)

func TestScriptedReturnsInOrderPerStage(t *testing.T) {
	s := llm.NewScripted().Add("a", "1", "2").Add("b", "x")
	ctx := context.Background()
	for _, want := range []struct{ stage, content string }{{"a", "1"}, {"b", "x"}, {"a", "2"}} {
		resp, err := s.Complete(ctx, llm.Request{Stage: want.stage})
		if err != nil || resp.Content != want.content {
			t.Fatalf("%s: %q, %v", want.stage, resp.Content, err)
		}
	}
	if _, err := s.Complete(ctx, llm.Request{Stage: "a"}); err == nil || err.Error() != "Scripted: no more responses for stage a" {
		t.Fatalf("err = %v", err)
	}
	if len(s.Requests) != 4 {
		t.Fatalf("Requests = %d", len(s.Requests))
	}
}
