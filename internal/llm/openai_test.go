package llm_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/llm"
)

type sentRequest struct {
	Model          string        `json:"model"`
	Messages       []llm.Message `json:"messages"`
	ResponseFormat struct {
		Type       string `json:"type"`
		JSONSchema *struct {
			Name   string `json:"name"`
			Strict bool   `json:"strict"`
		} `json:"json_schema"`
	} `json:"response_format"`
}

func reply(w http.ResponseWriter, content string) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"choices": []any{map[string]any{"message": map[string]any{"content": content}}},
		"usage":   map[string]any{"prompt_tokens": 10, "completion_tokens": 5},
	})
}

func newClient(url string) *llm.OpenAI {
	c := llm.NewOpenAI(url, "key", "m1")
	c.Backoff = func(int) time.Duration { return 0 }
	return c
}

var req = llm.Request{
	Stage: "triage", System: "sys", SchemaName: "triage",
	Messages: []llm.Message{{Role: "user", Content: "hi"}},
	Schema:   json.RawMessage(`{"type":"object"}`),
}

func TestCompleteSendsSchemaAndParsesContent(t *testing.T) {
	var got sentRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" || r.Header.Get("Authorization") != "Bearer key" {
			t.Errorf("path = %s, auth = %s", r.URL.Path, r.Header.Get("Authorization"))
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode request: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		reply(w, "```json\n{\"ok\":true}\n```")
	}))
	defer srv.Close()

	resp, err := newClient(srv.URL+"/").Complete(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != `{"ok":true}` || resp.Usage.PromptTokens != 10 {
		t.Fatalf("resp = %+v", resp)
	}
	if resp.Format != "json_schema" {
		t.Fatalf("resp.Format = %q", resp.Format)
	}
	if got.Model != "m1" || got.ResponseFormat.Type != "json_schema" || !got.ResponseFormat.JSONSchema.Strict {
		t.Fatalf("请求 = %+v", got)
	}
	if got.Messages[0].Role != "system" || got.Messages[1].Content != "hi" {
		t.Fatalf("messages = %+v", got.Messages)
	}
}

func TestCompleteRetriesOn429(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) <= 2 {
			http.Error(w, "slow down", http.StatusTooManyRequests)
			return
		}
		reply(w, `{}`)
	}))
	defer srv.Close()
	if _, err := newClient(srv.URL).Complete(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 3 {
		t.Fatalf("calls = %d", calls.Load())
	}
}

func TestCompleteGivesUpAfterMaxRetries(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "boom", http.StatusBadGateway)
	}))
	defer srv.Close()
	_, err := newClient(srv.URL).Complete(context.Background(), req)
	var he *llm.HTTPError
	if !errors.As(err, &he) || he.Status != http.StatusBadGateway || calls.Load() != 4 {
		t.Fatalf("err = %v, calls = %d", err, calls.Load())
	}
	if err.Error() != "model service returned 502: boom\n" {
		t.Fatalf("err = %q", err)
	}
	zh, _ := i18n.Match("zh-CN")
	if got := zh.Error(err); got != "模型服务返回 502：boom\n" || he.Body != "boom\n" {
		t.Fatalf("zh-CN = %q, body = %q", got, he.Body)
	}
}

func TestCompleteInvalidResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[]}`))
	}))
	defer srv.Close()
	_, err := newClient(srv.URL).Complete(t.Context(), req)
	if err == nil || err.Error() != "model service response contains no choices" {
		t.Fatalf("err = %v", err)
	}
}

func TestCompleteFallsBackToJSONObject(t *testing.T) {
	var formats []string
	var lastSystem string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got sentRequest
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode request: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		formats = append(formats, got.ResponseFormat.Type)
		lastSystem = got.Messages[0].Content
		if got.ResponseFormat.Type == "json_schema" {
			http.Error(w, `{"error":"response_format json_schema not supported"}`, http.StatusBadRequest)
			return
		}
		reply(w, `{}`)
	}))
	defer srv.Close()
	resp, err := newClient(srv.URL).Complete(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Format != "json_object" {
		t.Fatalf("resp.Format = %q", resp.Format)
	}
	if strings.Join(formats, ",") != "json_schema,json_object" {
		t.Fatalf("formats = %v", formats)
	}
	if !strings.Contains(lastSystem, `{"type":"object"}`) {
		t.Fatalf("退回 json_object 时 system 里应当带上 schema：%q", lastSystem)
	}
}

func TestCompleteDoesNotRetry401(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "bad key", http.StatusUnauthorized)
	}))
	defer srv.Close()
	if _, err := newClient(srv.URL).Complete(context.Background(), req); err == nil || calls.Load() != 1 {
		t.Fatalf("err = %v, calls = %d", err, calls.Load())
	}
}

func TestCompleteRedactsAPIKeyFromErrorBody(t *testing.T) {
	const key = "secret-api-key"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, r.Header.Get("Authorization"), http.StatusBadRequest)
	}))
	defer srv.Close()
	c := llm.NewOpenAI(srv.URL, key, "m1")
	_, err := c.Complete(context.Background(), req)
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), key) {
		t.Fatalf("错误泄漏 API key：%v", err)
	}
}

func TestObserve(t *testing.T) {
	var seen []string
	c := llm.Observe(llm.NewScripted().Add("triage", `{}`), func(r llm.Request, resp llm.Response, err error, _ time.Duration) {
		seen = append(seen, r.Stage+":"+resp.Content)
	})
	if _, err := c.Complete(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if strings.Join(seen, ",") != "triage:{}" {
		t.Fatalf("seen = %v", seen)
	}
}

func TestHTTPErrorLocalizeTruncatesByRune(t *testing.T) {
	he := &llm.HTTPError{Status: http.StatusBadGateway, Body: strings.Repeat("中", 505)}
	got := he.Error()
	if !utf8.ValidString(got) {
		t.Fatalf("截断后不是有效 UTF-8：%q", got)
	}
	wantBody := strings.Repeat("中", 500) + "…"
	if !strings.HasSuffix(got, wantBody) {
		t.Fatalf("got = %q, want suffix %q", got, wantBody)
	}
}

func TestCompleteRejectsOversizedResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", 65)))
	}))
	defer srv.Close()
	c := newClient(srv.URL)
	c.MaxResponseBytes = 64
	_, err := c.Complete(context.Background(), req)
	if err == nil || !strings.Contains(err.Error(), "64 bytes") {
		t.Fatalf("err = %v", err)
	}
	zh, _ := i18n.Match("zh-CN")
	if got := zh.Error(err); !strings.Contains(got, "64 字节上限") {
		t.Fatalf("zh-CN = %q", got)
	}
}
