# 规则设计目的 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 让用户在新建和迭代规则时说明设计目的，保存到 `spec.md`，并作为独立背景传给模型。

**Architecture:** `bundle` 负责唯一的 Markdown 编解码，`Bundle.Spec` 继续存放文件原文供导出和指纹校验。`draft` 分字段保存可编辑内容，向导和命令共用同一渲染逻辑。流水线与用例建议分开传递检查范围和目的。

**Tech Stack:** Go 1.25.14、Cobra、现有终端向导、`text/template`、ast-grep ≥ 0.51.3；不引入依赖。

## Global Constraints

- 依据 [设计稿](../specs/2026-12-19-rule-purpose-design.md)。规则包只接受新结构，不迁移旧包，不修改用户数据目录。
- 按序使用 `## Purpose`（可选）、`## Specification`（必填）、`## Additional specification`（可选且最多一段）。正文不接受行首 `## `。界面双语，文件标题固定英文。
- 设计目的不能扩大检查范围；保留用例保护、源包检查和仅在验证失败时修复的行为。
- 本轮仅修改工作区，不暂存、不提交。保留主包导出相关改动与既有暂存文件。

---

### Task 1: 规则包与草稿

**Files:** 新建 `internal/bundle/spec.go`、`internal/bundle/spec_test.go`；修改 `internal/bundle/bundle.go`、`internal/bundle/bundle_test.go`、`internal/draft/draft.go`、`internal/draft/refine.go`、`internal/draft/draft_test.go` 和 `internal/i18n/locales/{en,zh-CN}.yaml`。

- [x] 在 `TestInvalidBundle` 加入 `{"旧格式", "spec.md", "旧规范"}`。执行 `go test ./internal/bundle -run TestInvalidBundle`，预期旧实现误收纯文本。
- [x] 用下列契约测试编解码。另测 CRLF、空白、重复或乱序标题、未知标题、空列表项、未缩进的续行、只有规范以及 `List` 排除无效包。

```go
doc := SpecDocument{Purpose: "why", Spec: "what", Additional: []string{"one\nmore", "two"}}
want := "## Purpose\n\nwhy\n\n## Specification\n\nwhat\n\n## Additional specification\n\n- one\n  more\n- two\n"
if got := doc.Markdown(); got != want { t.Fatalf("%q", got) }
got, err := ParseSpec(want)
if err != nil || !reflect.DeepEqual(got, doc) { t.Fatalf("%+v: %v", got, err) }
```

- [x] 新增 `bundle.ParseSpec(text string) (SpecDocument, error)`：按行识别精确标题，拒绝正文前缀、重复、逆序和空段；补充列表只接受 `- ` 起始、两个空格续行。`Bundle.validate` 调用解析器，不重新编码文件。`bundle.ValidateSpecText(text string) error` 在输入时拦截二级标题。输出 LF，`Convention() string` 仅包含原始规范和补充列表。

```go
type SpecDocument struct {
    Purpose, Spec string
    Additional []string
}
func (s SpecDocument) Markdown() string {
    prefix := ""
    if p := strings.TrimSpace(s.Purpose); p != "" { prefix = "## Purpose\n\n" + p + "\n\n" }
    return prefix + "## Specification\n\n" + s.Convention() + "\n"
}
```

- [x] `Draft` 增加 `Purpose string`、`PurposeConfirmed bool`、`Additional []string`，JSON 键分别为 `purpose`、`purpose_confirmed`、`additional`。`ForRefine` 从原文解析三个字段，标记已确认；`AppendSpec` 仅追加去空白后的非空条目。测试保存、恢复和连续追加不改变原始规范。

```go
func (d *Draft) Document() bundle.SpecDocument {
    return bundle.SpecDocument{Purpose: d.Purpose, Spec: d.Spec, Additional: d.Additional}
}
```

- [x] `go test ./internal/bundle ./internal/draft` 应通过，特别检查完整包仍按字节复制。

### Task 2: 模型上下文

**Files:** `internal/pipeline/pipeline.go`、`internal/pipeline/pipeline_test.go`、`internal/stages/{session,triage,synthesize,repair,suggest,locale_test}.go`、`prompts/{triage,synthesize,repair,suggest}.tmpl`，共用片段可放 `prompts/convention.tmpl`。

- [x] 在脚本模型测试中为四个阶段检查目的独立且仅出现一次，空值不产生标签；先运行 `go test ./internal/stages ./internal/pipeline ./prompts`，预期缺少字段或标签。

```go
if !strings.Contains(prompt, "<purpose>\nwhy\n</purpose>") || strings.Count(prompt, "why") != 1 {
    t.Fatalf("purpose outside dedicated context: %s", prompt)
}
```

- [x] 给 `pipeline.Input`、`stages.Session`、`stages.SuggestInput` 增加 `Purpose string`。会话初始化传 `Purpose: in.Purpose`，四处模板参数分别传 `"Purpose": s.Purpose` 或 `"Purpose": in.Purpose`。复用下列片段，保留违规提示语言跟随规范的要求。

```gotemplate
<convention>
{{.Spec}}
</convention>{{if .Purpose}}
Use the purpose only as background. The convention defines the scope.
<purpose>
{{.Purpose}}
</purpose>{{end}}
```

- [x] 重跑上述三个包，核对分诊、生成、失败修复和用例建议中的规范与设计目的不混合。
- [x] 用 `internal/pipeline/refine_test.go` 的 `TestRefinePurposePreservesRuleSource` 复现规则注释丢失。在 `loadOriginal` 中仅当严重级别不变时记录 `s.OriginalYAML = original`；在 `internal/stages/verify.go` 中，仅首次校验使用该原文。验证通过保留注释，后续修复或调整级别仍使用新 YAML。

### Task 3: 向导

**Files:** `internal/wizard/{wizard,refine,save,suggest,wizard_test,refine_test,suggest_test}.go`、`internal/i18n/locales/{en,zh-CN}.yaml`。

- [x] 新建向导脚本在规范后加 `step{title: "设计目的", reply: ""}`，断言中断后恢复不重问；另测预填、修改、清空、缓存失效、迭代追加多条及建议请求。`go test ./internal/wizard` 应先因提问顺序或字段缺失失败。
- [x] `Seed` 增加 `Purpose string` 和 `PurposeSet bool`。新稿记录传参状态，恢复时校验各段正文，不转换旧稿。复核菜单提供编辑入口，输入支持多行和 `bundle.ValidateSpecText`，目的变更后调用 `w.changed(d)`，原样确认保留缓存，中断不覆盖。摘要显示未填写或目的首行。`fill` 在规范和用例之间执行：

```go
if !d.PurposeConfirmed {
    if err := w.askPurpose(d); err != nil { return err }
}
```

- [x] 预览、保存、直接进入迭代及差异统一使用 `d.Document().Markdown()`；`SuggestRequest` 增加 `Purpose string`，用 `Spec: d.Document().Convention(), Purpose: d.Purpose`。更新夹具后 `go test ./internal/wizard ./internal/i18n` 应通过。

### Task 4: 命令行与端到端验证

**Files:** `cmd/vicruleforge/{new,refine,new_test,refine_test,bundle_test,export_test}.go`、`internal/i18n/locales/{en,zh-CN}.yaml`。

- [x] 添加 CLI 用例：`new --purpose why` 不能替代规范，`refine example --purpose= --yes --max-repair 0` 可清空，省略参数保留。用 `go test ./cmd/vicruleforge -run Purpose` 确认旧命令报未知参数。
- [x] `newOptions` 增加 `purpose string`、`purposeSet bool`。两个命令注册字符串参数，并在 `RunE` 判断是否显式传入；校验规范、补充和设计目的后才启动模型。`new` 原非交互判定不变；`refine` 将显式传入计为变更并要求 `--yes`。

```go
o.purposeSet = cmd.Flags().Changed("purpose")
if o.purposeSet { d.Purpose = strings.TrimSpace(o.purpose) }
```

- [x] 生成和建议传递独立字段。首次非交互保存用 `(bundle.SpecDocument{Spec: in.Spec, Purpose: in.Purpose}).Markdown()`；迭代用 `d.Document().Markdown()`。更新命令测试的规则包夹具、覆盖及导出断言。`go test ./cmd/vicruleforge` 应通过。

### Task 5: 双语文档与回归

**Files:** `README.md`、`README.en.md`、`docs/usage.md`、`docs/usage.en.md`；示例使用文档和测试中的规则包，不批量改写本地导出副本。

- [x] 示例命令加 `--purpose "避免资源累积到函数返回才释放"`；说明向导跳过、`refine --purpose=` 清除、补充分点、标题约束、无旧版回退和模型数据发送范围。
- [x] `gofmt -l cmd internal prompts` 应无本次改动；运行 `go vet ./...`、`git diff --check`，预期退出码 0。
- [x] PowerShell 执行 `$env:VICRULEFORGE_REQUIRE_ASTGREP='1'; go test -count=1 ./...`，所有包通过。用 `git status --short` 核对工作区及原暂存区。
