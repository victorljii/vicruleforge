# 修复反馈 Implementation Plan

**Goal:** 修复无效 YAML 导致漏报上下文丢失和修复轮次浪费的问题。

**Architecture:** `stages` 从已有 `Session.Attempts` 生成反馈，`pipeline` 控制预算与可选人工回调，交互 CLI 负责收集提示。

**Tech Stack:** Go、Go templates、ast-grep、脚本化模型响应。

## Global Constraints

不修改冻结用例、正式规则包及现有草稿；零轮模式不调用修复模型；不依赖线上服务测试。

### 1. 修复上下文
- [x] 在 `internal/stages/repair_test.go` 复现规则被拒后用例消失，确认新一轮校验取代旧失败。
- [x] 修改 `internal/stages/repair.go` 和 `prompts/repair.tmpl`，区分历史和本轮，提示嵌套关系与重复键。运行 `go test ./internal/stages`。

### 2. 预算与交互
- [x] 在 `internal/pipeline/refine_test.go` 和 `internal/wizard/wizard_test.go` 覆盖独立预算、耗尽、零轮、人工补充和取消；验证已有行为不能通过新测试。
- [x] 修改 `internal/pipeline/pipeline.go`、`internal/stages/session.go` 和交互向导，记录总轮数及纠错、人工轮数；在 `cmd/vicruleforge/new.go` 只给交互调用绑定回调。
- [x] 用 `go test ./internal/pipeline ./internal/wizard` 校验自动上限和交互退出。

### 3. 回归
- [x] 在 `cmd/vicruleforge/refine_test.go` 验证 Java 声明与引用，更新 CLI 帮助和 README。
- [x] 运行 `go test -count=1 ./...`、`go vet ./...` 和 `git diff --check`；构建便携版，检查 `refine --help` 与草稿列表。
