package llm

import (
	"context"
	"sync"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

// Scripted 按阶段依次返回预设响应，并记下收到的请求，用于测试。
type Scripted struct {
	mu        sync.Mutex
	responses map[string][]string
	Requests  []Request
}

func NewScripted() *Scripted { return &Scripted{responses: map[string][]string{}} }

func (s *Scripted) Add(stage string, contents ...string) *Scripted {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.responses[stage] = append(s.responses[stage], contents...)
	return s
}

func (s *Scripted) Complete(_ context.Context, req Request) (Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Requests = append(s.Requests, req)
	q := s.responses[req.Stage]
	if len(q) == 0 {
		return Response{}, i18n.NewError("llm.scripted_exhausted", i18n.Data{"Stage": req.Stage})
	}
	s.responses[req.Stage] = q[1:]
	return Response{Content: q[0]}, nil
}
