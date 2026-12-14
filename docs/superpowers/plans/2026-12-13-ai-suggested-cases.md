# AI 生成用例 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 向导里输入 `?ai` 或在复核菜单选择后，由 AI 生成一批用例供用户逐条审阅。

**Architecture:** 新增独立阶段 `stages.Suggest`；向导通过注入的 `Suggest` 函数调用它，审阅流程只依赖 `ask.Prompter`。

**Tech Stack:** Go 1.25.14，沿用现有 `llm`、`prompts`、`ask`、`draft`。

## Global Constraints

- 所有 `go` 命令使用 `GOTOOLCHAIN=local`，不新增依赖。
- 每批 4 条；保留的用例 `source` 为 `ai`。
- 用户可见文字中文，提示词英文。

---

### Task 1: Suggest 阶段

**Files:**
- Create: `internal/stages/suggest.go`, `internal/stages/suggest_test.go`, `prompts/suggest.tmpl`
- Modify: `internal/stages/schemas.go`, `internal/stages/schemas_test.go`

**Interfaces:**
- Produces: `type Example struct{Expect Expect; Code string}`；`type SuggestInput struct{Spec string; Expect Expect; Existing []Example; Hint string; Count int}`；`type Suggestion struct{Title, Code string}`；`Suggest(ctx, d *Deps, in SuggestInput) ([]Suggestion, []string, error)`。

- [ ] 测试：三条输出里一条无法解析 → 返回两条和一条警告；prompt 含规范、已有用例、要求、合规时含 near miss 指令；连续两次空数组 → 报错。
- [ ] 实现并通过。

### Task 2: 向导审阅流程

**Files:**
- Create: `internal/wizard/suggest.go`
- Modify: `internal/wizard/wizard.go`, `internal/wizard/cases.go`, `internal/wizard/wizard_test.go`, `internal/draft/draft.go`

**Interfaces:**
- Consumes: `ask.Prompter`、`draft.Store`
- Produces: `draft.SourceAI = "ai"`；`wizard.Suggestion{Title, Code string}`；`wizard.SuggestRequest{Spec, Expect string; Existing []draft.Case; Hint string}`；`Wizard.Suggest func(context.Context, SuggestRequest) ([]Suggestion, error)`。

- [ ] 测试：输入框 `?ai` → 保留、修改后保留、丢弃 → 再生成（带要求，Existing 含已保留）→ 丢弃剩余 → 继续；调用失败回到输入框；复核菜单生成合规用例；未配置时 `?ai` 被拒。
- [ ] 实现并通过。

### Task 3: 命令接线与文档

**Files:**
- Modify: `cmd/vicruleforge/new.go`, `README.md`

- [ ] `forge.suggest` 单独写运行记录，调用 `stages.Suggest`，打印丢弃警告。
- [ ] README 增加 `?ai` 用法。
- [ ] `go vet ./...`、`go test ./...` 通过；gofmt 检查（转 LF 后）。
