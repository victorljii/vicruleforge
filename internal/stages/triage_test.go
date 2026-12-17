package stages_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/i18n"
	"github.com/victorljii/vicruleforge/internal/lang/golang"
	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/internal/stages"
)

const triageOK = `{"verdict":"expressible","reason":"纯语法结构","limitations":[],` +
	`"rule_id":"no-defer-in-loop","severity":"warning","message":"不要在循环里 defer"}`

func triageSession() *stages.Session {
	s := &stages.Session{Spec: "for 循环里禁止 defer"}
	s.AddCase(stages.OriginUser, stages.ExpectInvalid, "package p\n\nfunc f() {}\n")
	return s
}

func TestTriageSetsMetaAndAppliesOverrides(t *testing.T) {
	sc := llm.NewScripted().Add("triage", triageOK)
	d := &stages.Deps{LLM: sc, Lang: golang.New()}
	s := triageSession()
	err := stages.Triage(context.Background(), d, s, stages.Overrides{Severity: "error"})
	if err != nil {
		t.Fatal(err)
	}
	if s.Meta.ID != "no-defer-in-loop" || s.Meta.Severity != "error" || s.Meta.Language != "go" {
		t.Fatalf("meta = %+v", s.Meta)
	}
	prompt := sc.Requests[0].Messages[0].Content
	if !strings.Contains(prompt, "for 循环里禁止 defer") || !strings.Contains(prompt, "func f() {}") {
		t.Fatalf("prompt 缺少规范或示例：\n%s", prompt)
	}
	if sc.Requests[0].SchemaName != "triage" {
		t.Fatalf("schema name = %s", sc.Requests[0].SchemaName)
	}
}

func TestTriageUnexpressible(t *testing.T) {
	out := `{"verdict":"unexpressible","reason":"需要类型信息","limitations":[],` +
		`"rule_id":"x","severity":"warning","message":"m"}`
	d := &stages.Deps{LLM: llm.NewScripted().Add("triage", out), Lang: golang.New()}
	err := stages.Triage(context.Background(), d, triageSession(), stages.Overrides{})
	var ue *stages.UnexpressibleError
	if !errors.As(err, &ue) || ue.Reason != "需要类型信息" {
		t.Fatalf("err = %v", err)
	}
}

func TestTriageRetriesOnceOnBadOutput(t *testing.T) {
	sc := llm.NewScripted().Add("triage", `{"verdict":"maybe"}`, triageOK)
	d := &stages.Deps{LLM: sc, Lang: golang.New()}
	if err := stages.Triage(context.Background(), d, triageSession(), stages.Overrides{}); err != nil {
		t.Fatal(err)
	}
	second := sc.Requests[1].Messages
	if len(second) != 3 || second[1].Role != "assistant" ||
		!strings.Contains(second[2].Content, "invalid") {
		t.Fatalf("重试请求 = %+v", second)
	}
}

func TestTriageDoesNotLeakFieldsAcrossRetries(t *testing.T) {
	first := `{"verdict":"maybe","reason":"r","limitations":[],"rule_id":"a",` +
		`"severity":"warning","message":"m"}`
	second := `{"verdict":"expressible","reason":"r","limitations":[],` +
		`"rule_id":"ok-rule","severity":"warning"}`
	sc := llm.NewScripted().Add("triage", first, second)
	d := &stages.Deps{LLM: sc, Lang: golang.New()}
	err := stages.Triage(context.Background(), d, triageSession(), stages.Overrides{})
	if err == nil {
		t.Fatal("第二次省略 message 时不应因泄漏第一次的字段而通过")
	}
}

func TestTriageRejectsTrailingJSONContent(t *testing.T) {
	sc := llm.NewScripted().Add("triage", triageOK+" trailing", triageOK)
	d := &stages.Deps{LLM: sc, Lang: golang.New()}
	if err := stages.Triage(context.Background(), d, triageSession(), stages.Overrides{}); err != nil {
		t.Fatal(err)
	}
	if len(sc.Requests) != 2 {
		t.Fatalf("requests = %d, want 2", len(sc.Requests))
	}
}

func TestTriageFailsAfterTwoBadOutputs(t *testing.T) {
	sc := llm.NewScripted().Add("triage", `not json`, `{"verdict":"maybe"}`)
	d := &stages.Deps{LLM: sc, Lang: golang.New()}
	if err := stages.Triage(context.Background(), d, triageSession(), stages.Overrides{}); err == nil {
		t.Fatal("连续两次不合格应当报错")
	}
}

func TestTriageRejectsInvalidOverride(t *testing.T) {
	d := &stages.Deps{LLM: llm.NewScripted().Add("triage", triageOK), Lang: golang.New()}
	zh, _ := i18n.Match("zh-CN")
	err := stages.Triage(i18n.With(t.Context(), zh), d, triageSession(), stages.Overrides{RuleID: "Bad ID"})
	if err == nil || !strings.Contains(zh.Error(err), "规则 ID") {
		t.Fatalf("err = %v", err)
	}
}
