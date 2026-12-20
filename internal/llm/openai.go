package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/victorljii/vicruleforge/internal/i18n"
)

const defaultMaxResponseBytes int64 = 10 << 20

type OpenAI struct {
	BaseURL string
	APIKey  string
	Model   string
	HTTP    *http.Client
	// MaxRetries 是遇到 429 或 5xx 时的最大重试次数。
	MaxRetries int
	// Backoff 返回第 n 次重试前的等待时间，n 从 0 开始。
	Backoff func(n int) time.Duration
	// MaxResponseBytes 是单次 HTTP 响应体允许读取的最大字节数，非正值时使用默认上限。
	MaxResponseBytes int64
}

func NewOpenAI(baseURL, apiKey, model string) *OpenAI {
	return &OpenAI{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		APIKey:     apiKey,
		Model:      model,
		HTTP:       &http.Client{Timeout: 5 * time.Minute},
		MaxRetries: 3,
		Backoff:    func(n int) time.Duration { return time.Second << n },
	}
}

type HTTPError struct {
	Status int
	Body   string
}

func (e *HTTPError) Error() string { return e.Localize(i18n.Locale{}) }

func (e *HTTPError) Localize(l i18n.Locale) string {
	body := e.Body
	if runes := []rune(body); len(runes) > 500 {
		body = string(runes[:500]) + "…"
	}
	return l.T("llm.http_error", i18n.Data{"Status": e.Status, "Body": body})
}

type chatRequest struct {
	Model          string         `json:"model"`
	Messages       []Message      `json:"messages"`
	ResponseFormat responseFormat `json:"response_format"`
}

type responseFormat struct {
	Type       string      `json:"type"`
	JSONSchema *jsonSchema `json:"json_schema,omitempty"`
}

type jsonSchema struct {
	Name   string          `json:"name"`
	Schema json.RawMessage `json:"schema"`
	Strict bool            `json:"strict"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Usage Usage `json:"usage"`
}

// Complete 优先用 json_schema 输出格式；服务端以 400 拒绝该格式时退回 json_object。
func (c *OpenAI) Complete(ctx context.Context, req Request) (Response, error) {
	resp, err := c.completeWithRetry(ctx, c.body(req, true))
	var he *HTTPError
	if errors.As(err, &he) && he.Status == http.StatusBadRequest && mentionsResponseFormat(he.Body) {
		resp, err = c.completeWithRetry(ctx, c.body(req, false))
		if err == nil {
			resp.Format = "json_object"
		}
		return resp, err
	}
	if err == nil {
		resp.Format = "json_schema"
	}
	return resp, err
}

const schemaInstruction = "\n\nReply with a single JSON object that matches this JSON Schema:\n"

func mentionsResponseFormat(body string) bool {
	b := strings.ToLower(body)
	return strings.Contains(b, "response_format") || strings.Contains(b, "json_schema")
}

func (c *OpenAI) body(req Request, schemaMode bool) chatRequest {
	system := req.System
	rf := responseFormat{Type: "json_object"}
	if schemaMode {
		rf = responseFormat{
			Type:       "json_schema",
			JSONSchema: &jsonSchema{Name: req.SchemaName, Schema: req.Schema, Strict: true},
		}
	} else {
		system += schemaInstruction + string(req.Schema)
	}
	msgs := append([]Message{{Role: "system", Content: system}}, req.Messages...)
	return chatRequest{Model: c.Model, Messages: msgs, ResponseFormat: rf}
}

func (c *OpenAI) completeWithRetry(ctx context.Context, body chatRequest) (Response, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return Response{}, err
	}
	for attempt := 0; ; attempt++ {
		resp, err := c.post(ctx, payload)
		var he *HTTPError
		retryable := errors.As(err, &he) && (he.Status == http.StatusTooManyRequests || he.Status >= 500)
		if !retryable || attempt >= c.MaxRetries {
			return resp, err
		}
		select {
		case <-ctx.Done():
			return Response{}, ctx.Err()
		case <-time.After(c.Backoff(attempt)):
		}
	}
}

func (c *OpenAI) post(ctx context.Context, payload []byte) (Response, error) {
	url := c.BaseURL + "/chat/completions"
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return Response{}, err
	}
	hreq.Header.Set("Content-Type", "application/json")
	hreq.Header.Set("Authorization", "Bearer "+c.APIKey)
	hresp, err := c.HTTP.Do(hreq)
	if err != nil {
		return Response{}, i18n.Wrap(err, "llm.request_failed")
	}
	defer hresp.Body.Close()
	limit := c.MaxResponseBytes
	if limit <= 0 {
		limit = defaultMaxResponseBytes
	}
	data, err := io.ReadAll(io.LimitReader(hresp.Body, limit+1))
	if err != nil {
		return Response{}, i18n.Wrap(err, "llm.read_response")
	}
	if int64(len(data)) > limit {
		return Response{}, i18n.NewError("llm.response_too_large", i18n.Data{"Limit": limit})
	}
	if hresp.StatusCode/100 != 2 {
		body := string(data)
		if c.APIKey != "" {
			body = strings.ReplaceAll(body, c.APIKey, "[REDACTED]")
		}
		return Response{}, &HTTPError{Status: hresp.StatusCode, Body: body}
	}
	var cr chatResponse
	if err := json.Unmarshal(data, &cr); err != nil {
		return Response{}, i18n.Wrap(err, "llm.parse_response")
	}
	if len(cr.Choices) == 0 {
		return Response{}, i18n.NewError("llm.no_choices")
	}
	return Response{Content: stripFence(cr.Choices[0].Message.Content), Usage: cr.Usage}, nil
}

// stripFence 去掉部分模型在 json_object 模式下仍会加的 Markdown 代码块。
func stripFence(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "```") {
		return s
	}
	s = strings.TrimPrefix(strings.TrimPrefix(s, "```json"), "```")
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "```"))
}
