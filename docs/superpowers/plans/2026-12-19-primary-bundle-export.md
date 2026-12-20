# Primary Bundle Export Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 只允许迭代主包，支持在保存后或随时离线导出完整规则包。

**Architecture:** 主包的读取和 ID 校验在迭代入口统一处理。导出复用 `bundle.CopyDir`、`Bundle.Save` 和向导的覆盖确认，模型流水线不参与独立导出。

**Tech Stack:** Go 1.25.14、Cobra、go-i18n、ast-grep 0.51.3。

## Global Constraints

- 保留 `new` 的行为；项目副本不是迭代来源，`-o` 导出三个原始文件，双目录模式只导出两个 YAML。
- 仅显式授权覆盖。完整包校验同名 ID；双目录模式按路径覆盖，不解析已有文件。保留旧草稿，不提交任何修改。

---

### Task 1: 主包入口和草稿

- [ ] 在 `cmd/vicruleforge/{refine,draft,new}_test.go` 和 `internal/wizard/refine_test.go` 中用临时目录构造主包与副本，检查路径被拒绝、旧草稿标记和主包搬迁恢复。

```go
if code := run([]string{"refine", external, "--severity", "error", "--yes", "--max-repair", "0"}, &out, &errb); code != exitError {
    t.Fatal("不能直接迭代项目目录")
}
```

- [ ] 运行 `go test ./cmd/vicruleforge ./internal/wizard -run 'Refine|DraftList|CommandLocaleHelp'`，确认旧实现仍接受路径或提示路径。
- [ ] `cmd/vicruleforge/refine.go` 和 `internal/wizard/refine.go` 只接受 ID，从 `bundles/<id>` 取得主包，使用 `internal/draft/refine.go` 构造带有 `Primary` 标记的草稿。只对主包草稿重新绑定当前目录并检查指纹。
- [ ] `internal/wizard/{wizard,save}.go` 用 ID 恢复并固定主包保存位置；`internal/draft/draft.go` 和 `cmd/vicruleforge/draft.go` 区分外部草稿和首次保存前的草稿。

### Task 2: 完整包导出和显式覆盖

- [ ] 在 `cmd/vicruleforge/export_test.go` 和 `cmd/vicruleforge/refine_test.go` 检查离线导出、确认取消、拒绝无授权覆盖、失败后重试和目录保护。运行 `go test ./cmd/vicruleforge -run 'Export|Refine'`，确认旧命令不支持导出。

```go
args := []string{"export", "example", "-o", parent, "--overwrite"}
if code := run(args, &out, &stderr); code != exitOK {
    t.Fatal(stderr.String())
}
```

- [ ] `cmd/vicruleforge/bundle.go` 注册 `export` 并复用主包读取；`cmd/vicruleforge/export.go` 实现独立导出，复用 `internal/wizard/save.go` 的确认逻辑。`refine` 增加仅针对副本的授权校验：

```go
if o.overwrite && (!o.yes || strings.TrimSpace(o.output) == "") {
    return i18n.NewError("cmd.refine.overwrite_requires_output")
}
```

- [ ] 同步 `internal/i18n/locales/en.yaml` 和 `internal/i18n/locales/zh-CN.yaml`。运行 `go test ./cmd/vicruleforge ./internal/wizard ./internal/draft ./internal/bundle ./internal/i18n`，预期全部通过。

### Task 3: 文档与验收

- [ ] 在 `README.md`、`README.en.md`、`docs/usage.md`、`docs/usage.en.md` 将按路径迭代改为按 ID 迭代和显式导出。更新迁移、重试、旧草稿和覆盖示例。
- [ ] 核对 `go run ./cmd/vicruleforge export --help`、`go run ./cmd/vicruleforge refine --locale zh-CN --help` 和手册参数。运行 `go test -count=1 ./...`、`go vet ./...`、`git diff --check`，预期全部退出 0。

### Task 4: ast-grep 双目录导出

- [ ] 在 `cmd/vicruleforge/export_project_test.go` 用临时主包和项目测试以下调用，先运行 `go test ./cmd/vicruleforge -run TestExportProject` 确认旧版拒绝新参数。

```go
args := []string{"export", "example", "--rule-dir", "rules", "--test-dir", "rule-tests"}
if code := run(args, &out, &stderr); code != exitOK {
    t.Fatal(stderr.String())
}
```

- [ ] `cmd/vicruleforge/{bundle,export}.go` 仅注册 `export` 的两个目录参数，与 `-o` 互斥，双语诊断放在 `internal/i18n/locales/{en,zh-CN}.yaml`。交互确认列出两个文件，未授权时不动已有文件。
- [ ] `internal/bundle/project.go` 按主包 ID 解析目标路径，先检查两个目标，再在各自目录暂存、发布并在错误时回滚。用 `internal/bundle/project_test.go` 模拟第二次发布失败，检查旧文件恢复和新文件清理。
- [ ] 在双语 README 和使用手册增加项目示例。使用临时 `sgconfig.yml` 运行 `ast-grep test --skip-snapshot-tests`，确认能发现并执行导出的规则测试。重新运行全量测试、静态检查和双语帮助检查。
