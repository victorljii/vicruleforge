# Java and Kotlin Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 从 CLI 到向导、AI 用例和验证都支持 Java 与 Kotlin。

**Architecture:** 复用语言注册表。两种语言共用 ast-grep CST 检查，各自配置片段包装和提示。生成和修复继续使用具名 AST。

**Tech Stack:** Go 1.25.14、ast-grep 0.51.3、Cobra、Bubble Tea。

## Global Constraints

默认 Go，旧草稿兼容，输出中文错误，不引入编译器依赖。保持 LF；不改本地配置、原有暂存内容或 Go 评测集。

---

### Task 1: 解析和语言插件

- [x] 在 `internal/lang/jvm/jvm_test.go` 用真实解析器测试 `repo.save(x);`、Java 独立方法、
  `fun String.log() = println(this)` 和循环；拒绝 `fun broken( {` 和缺少右花括号的 Java 类。
- [x] `go test ./internal/lang/...` 确认新插件缺失。
- [x] `internal/astgrep/dump.go` 共用树导出逻辑，增加 CST。`internal/lang/jvm` 用
  `NewJava` 和 `NewKotlin` 实现 `lang.Language`，检查 `ERROR`、`MISSING`，按顶层节点补全。
  在 `java.md`、`kotlin.md` 写入已验证的节点信息。
- [x] `go test ./internal/astgrep ./internal/lang/...` 应通过。

### Task 2: 命令和草稿

- [x] `cmd/vicruleforge/new_test.go` 扩展本地模型测试，分别从 Java 和 Kotlin 正反例
  生成规则，用 `language: java` 和 `language: kotlin` 校验产物。测试未知语言。
- [x] `internal/wizard/wizard_test.go` 测试省略语言恢复、旧草稿和跨语言换名；
  `go test ./cmd/vicruleforge ./internal/wizard` 先确认失败。
- [x] `cmd/vicruleforge/new.go` 注册插件、添加 `--lang`。在 `internal/draft/draft.go`
  持久化语言；`internal/wizard/wizard.go` 打开草稿后确定插件，供生成和建议共用。
- [x] 重跑上述两包的测试，期望全部通过。

### Task 3: 交互和交付

- [x] `internal/tui/complete_test.go` 用含 `.go`、`.java`、`.kt`、`.kts` 的目录验证过滤。
  `internal/wizard/wizard_test.go` 验证带注解的代码粘贴。先跑 `go test ./internal/tui ./internal/wizard`。
- [x] `internal/ask/ask.go`、`internal/tui/{complete,input}.go` 传递扩展名；
  `internal/wizard/{cases,suggest}.go` 两处使用同一补全设置。`prompts/suggest.tmpl` 去掉 Go 专用描述。
- [x] 更新 `README.md`、`Makefile` 的用法，使用 `TARGET_LANG` 避开系统 `LANG`。
- [x] 设置 `VICRULEFORGE_REQUIRE_ASTGREP=1`，运行 `go test -count=1 ./...`、
  `go vet ./...`、`go build -o bin/vicruleforge.exe ./cmd/vicruleforge`，检查 `new --help` 和 Git 差异。
