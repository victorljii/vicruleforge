// Package llm 定义模型调用接口和 OpenAI 兼容实现。
package llm

import (
	"context"
	"encoding/json"
	"time"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type Request struct {
	Stage      string          `json:"stage"`
	System     string          `json:"system"`
	Messages   []Message       `json:"messages"`
	SchemaName string          `json:"schema_name"`
	Schema     json.RawMessage `json:"schema"`
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
}

// Response.Content 是模型输出的 JSON 文本，由调用方解码和校验。
// Format 是实际使用的 response_format 类型（"json_schema" 或 "json_object"）；Scripted 留空。
type Response struct {
	Content string `json:"content"`
	Usage   Usage  `json:"usage"`
	Format  string `json:"format"`
}

type Client interface {
	Complete(ctx context.Context, req Request) (Response, error)
}

// Observe 包装 c，每次调用结束后把请求、响应、错误和耗时交给 fn。
func Observe(c Client, fn func(Request, Response, error, time.Duration)) Client {
	return observed{c: c, fn: fn}
}

type observed struct {
	c  Client
	fn func(Request, Response, error, time.Duration)
}

func (o observed) Complete(ctx context.Context, req Request) (Response, error) {
	start := time.Now()
	resp, err := o.c.Complete(ctx, req)
	o.fn(req, resp, err, time.Since(start))
	return resp, err
}
