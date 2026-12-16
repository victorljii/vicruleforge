# 草稿管理 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 支持列出、删除和交互式同名覆盖草稿，提交新规范前保留原稿。

**Architecture:** `internal/draft` 管理磁盘读写，Cobra 子命令负责本地列表和删除。向导从 `Seed` 建立全新对象，复用 `askSpec` 和 `Store.Save` 落盘。

**Tech Stack:** Go 1.25、Cobra、现有 `ask`、`tui` 和 Go testing。

## Global Constraints

- 不改变草稿格式、非交互生成和导出路径。旧版语言默认为 `go`。
- `draft` 子命令不依赖模型或 ast-grep。所有写入测试在 `t.TempDir()` 内进行。
- 删除和覆盖默认取消；覆盖不得先删除原稿。

---

### Task 1: 草稿列表

**Files:** `internal/draft/draft.go`、`cmd/vicruleforge/{root,new,draft,draft_test}.go`（后两者新建）。

**Interfaces:** `func (s Store) List() ([]Entry, error)` 返回仅含摘要及损坏标记的行；`func newDraftCmd(stdout, stderr io.Writer) *cobra.Command` 注册 `draft list`。

- [x] 使用现有 `run` 写 CLI 测试，在空目录、混合语言和损坏草稿下断言输出、排序和原文件保留。

```go
t.Setenv(home.EnvHome, t.TempDir())
var out, stderr bytes.Buffer
if run([]string{"draft", "list"}, &out, &stderr) != 0 || !strings.Contains(out.String(), "暂无草稿") {
    t.Fatal(out.String(), stderr.String())
}
```

- [x] `go test ./cmd/vicruleforge -run TestDraftList -count=1` 确认初始失败为缺少 `draft` 命令。
- [x] `os.ReadDir` 按名称遍历目录，`s.Load` 跳过缺失项、标记 `*CorruptError`，其余错误返回。摘要按 `UpdatedAt` 稳定倒序，保留同时间的名称顺序。复用 `new` 的存储路径，向 stdout 写出各行。

```go
slices.SortStableFunc(entries, func(a, b Entry) int {
    return b.UpdatedAt.Compare(a.UpdatedAt)
})
```

- [x] 重跑列表测试，要求 PASS，再检查 `git diff --check`。

### Task 2: 删除指定草稿

**Files:** `cmd/vicruleforge/draft.go`、`cmd/vicruleforge/draft_test.go`、`internal/draft/draft.go`、`internal/draft/draft_test.go`。

**Interfaces:** `draft delete <规则名> [--yes]` 调用 `Store.Delete(id string) error`，使用 `ask.Prompter.Choose` 进行确认。

- [x] 在临时目录准备 `keep` 和 `drop`，覆盖取消、Ctrl+C、无终端、无效名、不存在、损坏草稿及备份保留。

```go
if run([]string{"draft", "delete", "drop", "--yes"}, &out, &stderr) != 0 ||
    store.Exists("drop") || !store.Exists("keep") {
    t.Fatal(out.String(), stderr.String())
}
```

- [x] `go test ./internal/draft ./cmd/vicruleforge -run Delete -count=1` 确认新断言失败。
- [x] 先校验 `rule.ValidID`、检查目标存在，再按 `--yes` 与 `stdinIsTerminal()` 决定是否确认。只移除 `draft.json`，目录为空时清理目录，保留其他文件。

```go
key, err := prompt.Choose("确认删除草稿 "+id+"？", []ask.Choice{
    {Key: "cancel", Label: "取消（保留草稿）"},
    {Key: "delete", Label: "确认删除"},
})
```

- [x] 重跑删除测试，要求 PASS。

### Task 3: 同名覆盖和交付

**Files:** `internal/wizard/wizard.go`、`internal/wizard/wizard_test.go`、`README.md`。

**Interfaces:** 继续使用 `Wizard.Run` 和 `Seed`，提取 `func (s Seed) draft(id string) *draft.Draft` 构造未落盘对象。

- [x] 在 `newEnv` 脚本中分别检查取消确认、提交前退出（比较原始文件字节）、提交后中断、带 `--spec` 和同语言覆盖。

```go
e := newEnv(t,
    step{title: "怎么处理这份草稿", reply: "overwrite"},
    step{title: "确认覆盖", reply: "overwrite"},
    step{title: "要检查什么", err: ask.ErrCanceled},
)
```

- [x] `go test ./internal/wizard -run OverwriteDraft -count=1` 预期失败：没有 `overwrite` 选项。
- [x] 将覆盖选项放在菜单最后，取消确认返回菜单。确认时若无规范，在 `overwrite` 内由 `askSpec` 首次写入；已有规范时直接保存。保存成功后再进入 `fill`，避免取消时提示新稿已保存。

```go
if d.Spec == "" {
    err = w.askSpec(d)
} else {
    err = w.Store.Save(d)
}
```

- [x] 重跑向导测试，更新 README 中 `draft list`、`draft delete`、覆盖时机和 `--spec` 的说明。
- [x] `go test ./... -count=1`、`go vet ./...`、`git diff --check` 均应退出 0。`go build -o ./bin/vicruleforge.exe ./cmd/vicruleforge` 后在临时数据目录执行 `draft list`、`draft delete --help` 检查可执行文件。
