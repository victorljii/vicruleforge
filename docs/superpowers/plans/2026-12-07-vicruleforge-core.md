# VicRuleForge 核心闭环 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 做出第一个可运行版本：`vicruleforge new "<规范>" --bad x.go --good y.go` 跑完分诊、导出语法树、生成、校验、修复，把通过测试的 `ast-grep` 规则和测试文件打印到终端。

**Architecture:** 固定流水线。确定性部分（语言插件、`ast-grep` 封装、规则拼装、用例判定）先做，并用 4 个手写的评测用例验证；然后接入 OpenAI 兼容的模型客户端和三个 LLM 阶段，最后由 `pipeline` 包编排、`cmd/vicruleforge` 暴露命令。每个 LLM 阶段只调用一次模型，输出严格解码成结构体。

**Tech Stack:** Go 1.25、`github.com/spf13/cobra`、`gopkg.in/yaml.v3`、`ast-grep` 0.51.3（外部 CLI）、标准库 `net/http`、`go/parser`、`text/template`、`embed`。

**设计稿：** `docs/superpowers/specs/2026-12-03-vicruleforge-design.md`

## 范围

本计划覆盖设计稿的阶段 1～5（分诊、导出语法树、生成、校验、修复）和运行记录。以下内容留给下一份计划：回测、终端交互确认、按反馈迭代、写入 `ast-grep` 项目布局（含 `ast-grep test` 一致性检查）、`doctor` 命令、`.vicruleforge.yaml` 配置文件、模型响应的录制回放、`tools/eval` 评测脚本。

## Global Constraints

- Module 路径：`github.com/victorljii/vicruleforge`；Go 版本：1.25。
- 第三方依赖只允许 `github.com/spf13/cobra` 和 `gopkg.in/yaml.v3`。
- `ast-grep` 最低版本 `0.51.3`。查找顺序：环境变量 `VICRULEFORGE_ASTGREP` 指定的路径，其次 `PATH` 里的 `ast-grep`。不查找 `sg`（Linux 上它是 shadow-utils 的命令）。
- `ast-grep` 的行为以 0.51.3 实测为准：
  - `scan --json=stream` 每行一个 JSON 对象，`range.start.line` / `column` 从 0 开始；退出码 0 = 无 `error` 级命中，1 = 有 `error` 级命中，8 = 规则文件本身不合法（stderr 含 `Cannot parse rule`，原因在 `╰▻` 开头的行里）。
  - `run --debug-query=ast` 把语法树打在 stderr，从 `Debug AST:` 下一行开始；多个顶层节点时打印完树会以退出码 8 报错，单个节点且无命中时退出码 1。
  - `ast-grep test` 没有机器可读输出，本计划不使用。
- 用户可见的文字（错误、进度、警告）和代码注释用中文；发给模型的 prompt 用英文，并要求 `message` 使用规范原文的语言。
- 代码风格：单行不超过 100 个字符，没超长就不拆行；注释只写代码本身表达不了的约束。
- 需要真实 `ast-grep` 的测试一律通过 `astgreptest.Runner(t)` 获取：找不到或版本过低时跳过；设置环境变量 `VICRULEFORGE_REQUIRE_ASTGREP=1` 时改为失败（CI 设置）。
- 同时支持 Windows 和 Linux：路径一律用 `filepath`；读入的代码先把 `\r\n` 换成 `\n`。

## 本地准备

开始 Task 1 之前，确认本机有 `ast-grep` 0.51.3，任选一种：

```bash
npm install -g @ast-grep/cli@0.51.3
```

或者从 <https://github.com/ast-grep/ast-grep/releases/tag/0.51.3> 下载对应平台的压缩包，解压后设置：

```powershell
$env:VICRULEFORGE_ASTGREP = "C:\path\to\ast-grep.exe"
```

## 文件结构

| 文件 | 职责 |
| :--- | :--- |
| `cmd/vicruleforge/main.go` | 入口：信号处理、执行根命令、错误映射成退出码 |
| `cmd/vicruleforge/root.go` | 根命令 |
| `cmd/vicruleforge/new.go` | `new` 子命令：组装依赖、调用流水线、打印结果 |
| `cmd/vicruleforge/config.go` | 从参数和环境变量读取模型配置 |
| `internal/lang/lang.go` | 语言插件接口与注册表 |
| `internal/lang/golang/golang.go` | Go 插件：补全、语法检查 |
| `internal/lang/golang/hints.md` | Go 规则写作提示（注入 prompt） |
| `internal/astgrep/runner.go` | 查找二进制、执行命令、记录每次调用 |
| `internal/astgrep/version.go` | 版本解析与最低版本检查 |
| `internal/astgrep/dump.go` | 导出语法树 |
| `internal/astgrep/scan.go` | 扫描与 JSON 流解析 |
| `internal/astgrep/errors.go` | `ToolError`、`RuleError` |
| `internal/astgrep/astgreptest/astgreptest.go` | 测试用：获取真实 `ast-grep` 或跳过 |
| `internal/rule/rule.go` | 元信息校验、把规则主体拼成完整规则文件 |
| `internal/rule/tests.go` | 生成 `ast-grep` 测试文件 |
| `internal/llm/llm.go` | 模型调用接口、`Observe` 包装 |
| `internal/llm/openai.go` | OpenAI 兼容实现 |
| `internal/llm/scripted.go` | 测试用：按阶段返回预设响应 |
| `internal/runlog/runlog.go` | 运行记录目录 |
| `internal/stages/session.go` | `Session`、`Case`、`Attempt`、`Deps` |
| `internal/stages/llmcall.go` | 调模型、严格解码、不合格时重试一次 |
| `internal/stages/prepare.go` | 补全并检查用户示例 |
| `internal/stages/triage.go` | 分诊阶段 |
| `internal/stages/inspect.go` | 导出语法树阶段 |
| `internal/stages/synthesize.go` | 生成阶段 |
| `internal/stages/verify.go` | 校验阶段 |
| `internal/stages/repair.go` | 修复阶段 |
| `internal/stages/schemas.go` | 各 LLM 阶段的 JSON Schema |
| `internal/pipeline/pipeline.go` | 编排各阶段、打印进度、写运行记录 |
| `internal/evalset/evalset.go` | 读取评测用例 |
| `prompts/prompts.go` | 嵌入并渲染 prompt 模板 |
| `prompts/*.tmpl` | 各阶段 prompt |
| `testdata/eval/go/<用例>/` | 评测用例：`spec.md`、`bad.go`、`good.go`、`golden.yml`、`holdout/` |
| `.github/workflows/ci.yml` | Windows + Linux 上跑 `go vet` 和 `go test` |

---

### Task 1: 项目骨架与 CI

**Files:**
- Create: `go.mod`、`.gitignore`、`cmd/vicruleforge/main.go`、`cmd/vicruleforge/root.go`、`.github/workflows/ci.yml`
- Test: `cmd/vicruleforge/main_test.go`

**Interfaces:**
- Produces: `run(args []string, stdout, stderr io.Writer) int`、`newRootCmd(stdout, stderr io.Writer) *cobra.Command`、`exitCode(err error) int`（Task 12 会扩展）、包级变量 `version`。

- [ ] **Step 1: 初始化 module 和依赖**

```bash
go mod init github.com/victorljii/vicruleforge
go get github.com/spf13/cobra@latest gopkg.in/yaml.v3@v3.0.1
```

- [ ] **Step 2: 写 `.gitignore`**

```gitignore
/.vicruleforge/
/dist/
/vicruleforge
/vicruleforge.exe
```

- [ ] **Step 3: 写失败的测试 `cmd/vicruleforge/main_test.go`**

```go
package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestVersionFlag(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"--version"}, &out, &errb); code != 0 {
		t.Fatalf("退出码 = %d，stderr = %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "vicruleforge version dev") {
		t.Fatalf("stdout = %q", out.String())
	}
}
```

- [ ] **Step 4: 运行测试，确认失败**

Run: `go test ./cmd/vicruleforge/`
Expected: 编译失败，`undefined: run`

- [ ] **Step 5: 写 `cmd/vicruleforge/main.go`**

```go
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
)

const (
	exitOK    = 0
	exitError = 1
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	root := newRootCmd(stdout, stderr)
	root.SetArgs(args)
	if err := root.ExecuteContext(ctx); err != nil {
		fmt.Fprintln(stderr, "错误：", err)
		return exitCode(err)
	}
	return exitOK
}

func exitCode(err error) int {
	return exitError
}
```

- [ ] **Step 6: 写 `cmd/vicruleforge/root.go`**

```go
package main

import (
	"io"

	"github.com/spf13/cobra"
)

var version = "dev"

func newRootCmd(stdout, stderr io.Writer) *cobra.Command {
	root := &cobra.Command{
		Use:           "vicruleforge",
		Short:         "把代码约定编译成经过测试的 ast-grep 规则",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetOut(stdout)
	root.SetErr(stderr)
	return root
}
```

- [ ] **Step 7: 运行测试，确认通过**

Run: `go test ./cmd/vicruleforge/`
Expected: `ok`

- [ ] **Step 8: 写 `.github/workflows/ci.yml`**

```yaml
name: ci
on: [push, pull_request]
jobs:
  test:
    strategy:
      matrix:
        os: [ubuntu-latest, windows-latest]
    runs-on: ${{ matrix.os }}
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version-file: go.mod
      - uses: actions/setup-node@v4
        with:
          node-version: 22
      - run: npm install -g @ast-grep/cli@0.51.3
      - run: go vet ./...
      - run: go test ./...
        env:
          VICRULEFORGE_REQUIRE_ASTGREP: "1"
```

- [ ] **Step 9: Commit**

```bash
git add go.mod go.sum .gitignore cmd .github
git commit -m "chore: scaffold vicruleforge CLI and CI"
```

---

### Task 2: 语言插件接口与 Go 插件

**Files:**
- Create: `internal/lang/lang.go`、`internal/lang/golang/golang.go`、`internal/lang/golang/hints.md`
- Test: `internal/lang/lang_test.go`、`internal/lang/golang/golang_test.go`

**Interfaces:**
- Produces:
  - `lang.Language` 接口：`ID() string`、`Extensions() []string`、`Normalize(snippet string) (string, error)`、`Check(src string) error`、`PromptHints() string`
  - `lang.NewRegistry(langs ...Language) *Registry`、`(*Registry).Get(id string) (Language, error)`、`(*Registry).IDs() []string`
  - `golang.New() golang.Go`（值类型，实现 `lang.Language`，`ID()` 返回 `"go"`，`Extensions()` 返回 `[".go"]`）

- [ ] **Step 1: 写失败的测试 `internal/lang/lang_test.go`**

```go
package lang_test

import (
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/lang"
)

type fakeLang struct{ id string }

func (f fakeLang) ID() string                        { return f.id }
func (f fakeLang) Extensions() []string              { return []string{"." + f.id} }
func (f fakeLang) Normalize(s string) (string, error) { return s, nil }
func (f fakeLang) Check(string) error                { return nil }
func (f fakeLang) PromptHints() string               { return "" }

func TestRegistryGet(t *testing.T) {
	r := lang.NewRegistry(fakeLang{"b"}, fakeLang{"a"})
	l, err := r.Get("a")
	if err != nil || l.ID() != "a" {
		t.Fatalf("Get(a) = %v, %v", l, err)
	}
	if got := strings.Join(r.IDs(), ","); got != "a,b" {
		t.Fatalf("IDs() = %s", got)
	}
}

func TestRegistryGetUnknown(t *testing.T) {
	_, err := lang.NewRegistry(fakeLang{"a"}).Get("rust")
	if err == nil || !strings.Contains(err.Error(), "不支持的语言") {
		t.Fatalf("err = %v", err)
	}
}
```

- [ ] **Step 2: 写失败的测试 `internal/lang/golang/golang_test.go`**

```go
package golang_test

import (
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/lang/golang"
)

func TestNormalize(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"完整文件原样保留", "package q\n\nfunc f() {}", "package q\n\nfunc f() {}\n"},
		{"补 package 子句", "func f() {}", "package p\n\nfunc f() {}\n"},
		{
			"裸语句包进函数",
			"for {\n\tdefer x()\n}",
			"package p\n\nfunc _() {\n\tfor {\n\t\tdefer x()\n\t}\n}\n",
		},
		{"CRLF 转成 LF", "func f() {}\r\n", "package p\n\nfunc f() {}\n"},
	}
	g := golang.New()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := g.Normalize(tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNormalizeErrors(t *testing.T) {
	g := golang.New()
	for _, in := range []string{"", "   \n", "func f( {"} {
		if _, err := g.Normalize(in); err == nil {
			t.Errorf("Normalize(%q) 应当返回错误", in)
		}
	}
}

func TestCheck(t *testing.T) {
	g := golang.New()
	if err := g.Check("package p\n\nfunc f() {}\n"); err != nil {
		t.Fatalf("合法代码报错：%v", err)
	}
	if err := g.Check("package p\n\nfunc f( {\n"); err == nil {
		t.Fatal("语法错误没有报出来")
	}
}

func TestPromptHintsMentionsConversionPitfall(t *testing.T) {
	if !strings.Contains(golang.New().PromptHints(), "type_conversion_expression") {
		t.Fatal("Go 提示里缺少类型转换歧义的说明")
	}
}
```

- [ ] **Step 3: 运行测试，确认失败**

Run: `go test ./internal/lang/...`
Expected: 编译失败，`undefined: lang.NewRegistry`、`undefined: golang.New`

- [ ] **Step 4: 写 `internal/lang/lang.go`**

```go
// Package lang 定义语言插件接口。流水线只通过这个接口接触具体语言。
package lang

import (
	"fmt"
	"sort"
)

type Language interface {
	// ID 是 ast-grep 的语言标识，例如 "go"。
	ID() string
	// Extensions 是该语言源文件的扩展名，带点号；第一个用于写临时用例文件。
	Extensions() []string
	// Normalize 把代码片段补全成能被完整解析的源码。
	Normalize(snippet string) (string, error)
	// Check 检查补全后的源码有没有语法错误。
	Check(src string) error
	// PromptHints 返回注入生成和修复阶段 prompt 的语言提示。
	PromptHints() string
}

type Registry struct {
	langs map[string]Language
}

func NewRegistry(langs ...Language) *Registry {
	r := &Registry{langs: map[string]Language{}}
	for _, l := range langs {
		r.langs[l.ID()] = l
	}
	return r
}

func (r *Registry) Get(id string) (Language, error) {
	l, ok := r.langs[id]
	if !ok {
		return nil, fmt.Errorf("不支持的语言 %q，可选：%v", id, r.IDs())
	}
	return l, nil
}

func (r *Registry) IDs() []string {
	ids := make([]string, 0, len(r.langs))
	for id := range r.langs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
```

- [ ] **Step 5: 写 `internal/lang/golang/hints.md`**

```markdown
## Writing ast-grep rules for Go (tree-sitter-go)

Common node kinds:
- Declarations: `function_declaration`, `method_declaration`, `func_literal` (anonymous function)
- Statements: `for_statement` (range loops have a `range_clause` child), `if_statement`,
  `defer_statement`, `go_statement`, `return_statement`, `short_var_declaration`,
  `assignment_statement`, `expression_statement`
- A `block` contains a `statement_list`, which contains the statements
- Expressions: `call_expression` (fields `function`, `arguments`), `selector_expression`
  (fields `operand`, `field`), `identifier`, `field_identifier`, `interpreted_string_literal`

Pitfalls:
1. A pattern such as `pkg.Func($$$ARGS)` or `pkg.Func($A)` on its own is parsed as a
   `type_conversion_expression`, so it never matches a function call. To match a call, write:
       pattern:
         context: func _() { pkg.Func($$$ARGS) }
         selector: call_expression
2. `inside` checks only the direct parent by default. Add `stopBy: end` to search all ancestors.
   `stopBy: end` also crosses anonymous functions; to stop at a function boundary use
   `stopBy: { kind: func_literal }`.
3. A pattern must parse as a single syntax node. Combine several statements with `kind` plus
   `has`, `follows` or `precedes`.
4. `$X` matches exactly one node, `$$$X` matches zero or more nodes. Metavariable names use
   uppercase letters, digits and underscores only.
5. `regex` matches the whole text of a node; anchor it with `^` and `$` for exact matches.
```

- [ ] **Step 6: 写 `internal/lang/golang/golang.go`**

```go
// Package golang 是 Go 语言插件。
package golang

import (
	_ "embed"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"strings"
)

//go:embed hints.md
var hints string

type Go struct{}

func New() Go { return Go{} }

func (Go) ID() string { return "go" }

func (Go) Extensions() []string { return []string{".go"} }

func (Go) PromptHints() string { return hints }

func (Go) Check(src string) error {
	mode := parser.AllErrors | parser.SkipObjectResolution
	_, err := parser.ParseFile(token.NewFileSet(), "snippet.go", src, mode)
	return err
}

// Normalize 依次尝试：原样、补 package 子句、再包进函数体，返回第一个能解析的版本。
func (g Go) Normalize(snippet string) (string, error) {
	s := strings.TrimSpace(strings.ReplaceAll(snippet, "\r\n", "\n"))
	if s == "" {
		return "", errors.New("代码片段为空")
	}
	candidates := []string{
		s + "\n",
		"package p\n\n" + s + "\n",
		"package p\n\nfunc _() {\n" + indent(s) + "\n}\n",
	}
	var err error
	for _, c := range candidates {
		if err = g.Check(c); err == nil {
			return c, nil
		}
	}
	return "", fmt.Errorf("补全后仍无法解析：%w", err)
}

func indent(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = "\t" + l
		}
	}
	return strings.Join(lines, "\n")
}
```

- [ ] **Step 7: 运行测试，确认通过**

Run: `go test ./internal/lang/...`
Expected: 两个包都是 `ok`

- [ ] **Step 8: Commit**

```bash
git add internal/lang
git commit -m "feat(lang): add language plugin interface and Go plugin"
```

---

### Task 3: ast-grep 封装

**Files:**
- Create: `internal/astgrep/runner.go`、`internal/astgrep/version.go`、`internal/astgrep/dump.go`、`internal/astgrep/scan.go`、`internal/astgrep/errors.go`、`internal/astgrep/astgreptest/astgreptest.go`
- Test: `internal/astgrep/parse_test.go`（包内单元测试）、`internal/astgrep/integration_test.go`（`astgrep_test` 包，用真实二进制）

**Interfaces:**
- Produces:
  - `astgrep.MinVersion = "0.51.3"`、`astgrep.EnvBin = "VICRULEFORGE_ASTGREP"`
  - `type Exec struct { Args []string; Dir string; ExitCode int; Stdout, Stderr string; Duration time.Duration }`
  - `type Runner struct { Bin string; OnExec func(Exec) }`、`astgrep.Find() (*Runner, error)`
  - `(*Runner).CheckVersion(ctx) (string, error)`、`(*Runner).DumpAST(ctx, langID, code string) (string, error)`、`(*Runner).ScanRule(ctx, rulePath string, paths ...string) ([]Match, error)`
  - `type Match struct { File, Text, RuleID string; Line, Column, StartByte, EndByte int }`（行列从 0 开始）
  - `type RuleError struct { Message string }`、`type ToolError struct { Op string; Exec Exec }`
  - `astgreptest.Runner(t testing.TB) *astgrep.Runner`、`astgreptest.EnvRequire = "VICRULEFORGE_REQUIRE_ASTGREP"`

- [ ] **Step 1: 写失败的单元测试 `internal/astgrep/parse_test.go`**

测试数据取自 0.51.3 的实际输出。

```go
package astgrep

import (
	"strings"
	"testing"
)

func TestParseVersion(t *testing.T) {
	tests := []struct {
		in   string
		want [3]int
	}{
		{"ast-grep 0.51.3\n", [3]int{0, 51, 3}},
		{"ast-grep 1.2.3-beta.1", [3]int{1, 2, 3}},
	}
	for _, tt := range tests {
		got, err := ParseVersion(tt.in)
		if err != nil || got != tt.want {
			t.Errorf("ParseVersion(%q) = %v, %v", tt.in, got, err)
		}
	}
	if _, err := ParseVersion("garbage"); err == nil {
		t.Error("无法解析的版本应当报错")
	}
}

const multiNodeStderr = "Debug AST:\r\n" +
	"source_file (0,0)-(1,30)\r\n" +
	"  package_clause (0,0)-(0,9)\r\n" +
	"    package_identifier (0,8)-(0,9)\r\n" +
	"  function_declaration (1,0)-(1,30)\r\n" +
	"\r\n" +
	"Error: Cannot parse query as a valid pattern.\r\n" +
	"Help: The pattern either fails to parse or contains error.\r\n"

func TestExtractDebugTree(t *testing.T) {
	tree, ok := ExtractDebugTree(multiNodeStderr)
	want := "source_file (0,0)-(1,30)\n" +
		"  package_clause (0,0)-(0,9)\n" +
		"    package_identifier (0,8)-(0,9)\n" +
		"  function_declaration (1,0)-(1,30)\n"
	if !ok || tree != want {
		t.Fatalf("got %q, %v", tree, ok)
	}
	if _, ok := ExtractDebugTree("Error: something else\n"); ok {
		t.Fatal("没有 Debug AST 头时应当返回 false")
	}
}

const streamLine = `{"text":"defer x()","range":{"byteOffset":{"start":39,"end":48},` +
	`"start":{"line":1,"column":26},"end":{"line":1,"column":35}},"file":"cases\\valid_1.go",` +
	`"lines":"func f() { for { func() { defer x() }() } }\r","language":"Go",` +
	`"ruleId":"no-defer-in-loop","severity":"warning","note":null,"message":"m"}`

func TestParseStream(t *testing.T) {
	ms, err := ParseStream(strings.NewReader(streamLine + "\n\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := Match{
		File: `cases\valid_1.go`, Text: "defer x()", RuleID: "no-defer-in-loop",
		Line: 1, Column: 26, StartByte: 39, EndByte: 48,
	}
	if len(ms) != 1 || ms[0] != want {
		t.Fatalf("got %+v", ms)
	}
	if _, err := ParseStream(strings.NewReader("not json\n")); err == nil {
		t.Fatal("非 JSON 行应当报错")
	}
}

const badKindStderr = "Error: Cannot parse rule badkind.yml\n" +
	"Help: The file is not a valid ast-grep rule. Please refer to doc and fix the error.\n" +
	"✖ Caused by\n" +
	"╰▻ Fail to parse yaml as Rule.\n" +
	"╰▻ Kind `for_stmt` is invalid.\n"

func TestRuleErrorDetail(t *testing.T) {
	got := ruleErrorDetail(badKindStderr)
	if got != "Fail to parse yaml as Rule. / Kind `for_stmt` is invalid." {
		t.Fatalf("got %q", got)
	}
}
```

- [ ] **Step 2: 运行测试，确认失败**

Run: `go test ./internal/astgrep/`
Expected: 编译失败，`undefined: ParseVersion` 等

- [ ] **Step 3: 写 `internal/astgrep/errors.go`**

```go
package astgrep

import (
	"fmt"
	"strings"
)

// ToolError 表示 ast-grep 运行起来了但报告了意料之外的错误。
type ToolError struct {
	Op   string
	Exec Exec
}

func (e *ToolError) Error() string {
	msg := strings.TrimSpace(e.Exec.Stderr)
	return fmt.Sprintf("%s：ast-grep 退出码 %d：%s", e.Op, e.Exec.ExitCode, msg)
}

// RuleError 表示 ast-grep 拒绝了规则文件本身，例如 YAML 错误或未知的节点类型。
type RuleError struct {
	Message string
}

func (e *RuleError) Error() string { return "ast-grep 拒绝了这条规则：" + e.Message }

func ruleErrorDetail(stderr string) string {
	var parts []string
	for _, l := range strings.Split(strings.ReplaceAll(stderr, "\r\n", "\n"), "\n") {
		if i := strings.Index(l, "╰▻"); i >= 0 {
			parts = append(parts, strings.TrimSpace(l[i+len("╰▻"):]))
		}
	}
	if len(parts) == 0 {
		return strings.TrimSpace(stderr)
	}
	return strings.Join(parts, " / ")
}
```

- [ ] **Step 4: 写 `internal/astgrep/runner.go`**

```go
// Package astgrep 封装 ast-grep 命令行。参数和输出格式以 MinVersion 的行为为准。
package astgrep

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"
)

const EnvBin = "VICRULEFORGE_ASTGREP"

// Exec 是一次 ast-grep 调用的完整记录。
type Exec struct {
	Args     []string      `json:"args"`
	Dir      string        `json:"dir,omitempty"`
	ExitCode int           `json:"exit_code"`
	Stdout   string        `json:"stdout"`
	Stderr   string        `json:"stderr"`
	Duration time.Duration `json:"duration_ns"`
}

type Runner struct {
	Bin string
	// OnExec 在每次调用结束后收到完整记录，可为 nil。
	OnExec func(Exec)
}

func Find() (*Runner, error) {
	if p := os.Getenv(EnvBin); p != "" {
		return &Runner{Bin: p}, nil
	}
	p, err := exec.LookPath("ast-grep")
	if err != nil {
		return nil, fmt.Errorf("找不到 ast-grep：请安装 %s 或更高版本，或用环境变量 %s 指定路径", MinVersion, EnvBin)
	}
	return &Runner{Bin: p}, nil
}

func (r *Runner) exec(ctx context.Context, dir string, args ...string) (Exec, error) {
	cmd := exec.CommandContext(ctx, r.Bin, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "NO_COLOR=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	start := time.Now()
	err := cmd.Run()
	e := Exec{Args: args, Dir: dir, Stdout: stdout.String(), Stderr: stderr.String()}
	e.Duration = time.Since(start)
	var exitErr *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exitErr):
		e.ExitCode = exitErr.ExitCode()
		err = nil
	default:
		e.ExitCode = -1
	}
	if r.OnExec != nil {
		r.OnExec(e)
	}
	if ctx.Err() != nil {
		return e, ctx.Err()
	}
	if err != nil {
		return e, fmt.Errorf("运行 ast-grep 失败：%w", err)
	}
	return e, nil
}
```

- [ ] **Step 5: 写 `internal/astgrep/version.go`**

```go
package astgrep

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

const MinVersion = "0.51.3"

// ParseVersion 解析 `ast-grep --version` 的输出，例如 "ast-grep 0.51.3"。
func ParseVersion(out string) ([3]int, error) {
	var v [3]int
	f := strings.Fields(out)
	if len(f) < 2 {
		return v, fmt.Errorf("无法识别的版本输出：%q", out)
	}
	core, _, _ := strings.Cut(f[1], "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return v, fmt.Errorf("无法识别的版本号：%q", f[1])
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return v, fmt.Errorf("无法识别的版本号：%q", f[1])
		}
		v[i] = n
	}
	return v, nil
}

func less(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// CheckVersion 返回版本字符串；低于 MinVersion 时返回错误。
func (r *Runner) CheckVersion(ctx context.Context) (string, error) {
	e, err := r.exec(ctx, "", "--version")
	if err != nil {
		return "", err
	}
	got := strings.TrimSpace(e.Stdout)
	v, err := ParseVersion(got)
	if err != nil {
		return "", err
	}
	min, _ := ParseVersion("ast-grep " + MinVersion)
	if less(v, min) {
		return got, fmt.Errorf("%s 低于最低要求 %s", got, MinVersion)
	}
	return got, nil
}
```

- [ ] **Step 6: 写 `internal/astgrep/dump.go`**

```go
package astgrep

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// DumpAST 返回 code 的语法树，只含具名节点。
func (r *Runner) DumpAST(ctx context.Context, langID, code string) (string, error) {
	empty, err := os.MkdirTemp("", "vicruleforge-empty-*")
	if err != nil {
		return "", fmt.Errorf("创建临时目录失败：%w", err)
	}
	defer os.RemoveAll(empty)
	args := []string{"run", "--lang", langID, "--debug-query=ast", "--color", "never"}
	args = append(args, "--pattern", code, empty)
	e, err := r.exec(ctx, "", args...)
	if err != nil {
		return "", err
	}
	tree, ok := ExtractDebugTree(e.Stderr)
	// 多个顶层节点时 ast-grep 打印完树会以 8 退出，单个节点且无命中时以 1 退出。
	if !ok || (e.ExitCode != 0 && e.ExitCode != 1 && e.ExitCode != 8) {
		return "", &ToolError{Op: "导出语法树", Exec: e}
	}
	return tree, nil
}

// ExtractDebugTree 从 --debug-query 的 stderr 里截出语法树部分。
func ExtractDebugTree(stderr string) (string, bool) {
	lines := strings.Split(strings.ReplaceAll(stderr, "\r\n", "\n"), "\n")
	start := -1
	for i, l := range lines {
		if strings.HasPrefix(l, "Debug AST:") {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return "", false
	}
	var b strings.Builder
	for _, l := range lines[start:] {
		if l == "" || strings.HasPrefix(l, "Error:") {
			break
		}
		b.WriteString(l)
		b.WriteByte('\n')
	}
	return b.String(), b.Len() > 0
}
```

- [ ] **Step 7: 写 `internal/astgrep/scan.go`**

```go
package astgrep

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// Match 是一条命中。Line 和 Column 从 0 开始。
type Match struct {
	File      string
	Text      string
	RuleID    string
	Line      int
	Column    int
	StartByte int
	EndByte   int
}

type rawMatch struct {
	Text   string `json:"text"`
	File   string `json:"file"`
	RuleID string `json:"ruleId"`
	Range  struct {
		ByteOffset struct {
			Start int `json:"start"`
			End   int `json:"end"`
		} `json:"byteOffset"`
		Start struct {
			Line   int `json:"line"`
			Column int `json:"column"`
		} `json:"start"`
	} `json:"range"`
}

// ParseStream 解析 --json=stream 的输出，每行一个 JSON 对象。
func ParseStream(r io.Reader) ([]Match, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	var ms []Match
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var m rawMatch
		if err := json.Unmarshal(line, &m); err != nil {
			return nil, fmt.Errorf("解析 ast-grep 输出失败：%w", err)
		}
		ms = append(ms, Match{
			File: m.File, Text: m.Text, RuleID: m.RuleID,
			Line: m.Range.Start.Line, Column: m.Range.Start.Column,
			StartByte: m.Range.ByteOffset.Start, EndByte: m.Range.ByteOffset.End,
		})
	}
	return ms, sc.Err()
}

// ScanRule 用单条规则扫描 paths。规则本身不合法时返回 *RuleError。
func (r *Runner) ScanRule(ctx context.Context, rulePath string, paths ...string) ([]Match, error) {
	args := append([]string{"scan", "--rule", rulePath, "--json=stream", "--color", "never"}, paths...)
	e, err := r.exec(ctx, "", args...)
	if err != nil {
		return nil, err
	}
	switch {
	case e.ExitCode == 8 && strings.Contains(e.Stderr, "Cannot parse rule"):
		return nil, &RuleError{Message: ruleErrorDetail(e.Stderr)}
	case e.ExitCode == 0, e.ExitCode == 1 && !strings.Contains(e.Stderr, "Error:"):
		return ParseStream(strings.NewReader(e.Stdout))
	default:
		return nil, &ToolError{Op: "扫描", Exec: e}
	}
}
```

- [ ] **Step 8: 运行单元测试，确认通过**

Run: `go test ./internal/astgrep/`
Expected: `ok`

- [ ] **Step 9: 写 `internal/astgrep/astgreptest/astgreptest.go`**

```go
// Package astgreptest 为测试提供真实的 ast-grep。
package astgreptest

import (
	"context"
	"os"
	"testing"

	"github.com/victorljii/vicruleforge/internal/astgrep"
)

const EnvRequire = "VICRULEFORGE_REQUIRE_ASTGREP"

// Runner 返回可用的 ast-grep；找不到或版本过低时跳过测试，设置了 EnvRequire 时改为失败。
func Runner(t testing.TB) *astgrep.Runner {
	t.Helper()
	r, err := astgrep.Find()
	if err == nil {
		_, err = r.CheckVersion(context.Background())
	}
	if err != nil {
		if os.Getenv(EnvRequire) != "" {
			t.Fatalf("需要 ast-grep：%v", err)
		}
		t.Skipf("跳过：%v", err)
	}
	return r
}
```

- [ ] **Step 10: 写集成测试 `internal/astgrep/integration_test.go`**

```go
package astgrep_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/astgrep"
	"github.com/victorljii/vicruleforge/internal/astgrep/astgreptest"
)

const loopRule = `id: no-defer-in-loop
language: go
severity: warning
message: m
rule:
  kind: defer_statement
  inside:
    kind: for_statement
    stopBy:
      kind: func_literal
`

const deferInLoop = "package p\n\nfunc f() {\n\tfor {\n\t\tdefer x()\n\t}\n}\n"

const deferInClosure = "package p\n\nfunc f() {\n\tfor {\n\t\tfunc() { defer x() }()\n\t}\n}\n"

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDumpAST(t *testing.T) {
	r := astgreptest.Runner(t)
	ctx := context.Background()
	tree, err := r.DumpAST(ctx, "go", deferInLoop)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"function_declaration", "for_statement", "defer_statement"} {
		if !strings.Contains(tree, kind) {
			t.Errorf("多节点语法树里缺少 %s：\n%s", kind, tree)
		}
	}
	tree, err = r.DumpAST(ctx, "go", "for {\n\tdefer x()\n}")
	if err != nil || !strings.Contains(tree, "for_statement") {
		t.Fatalf("单节点语法树 = %q, %v", tree, err)
	}
}

func TestScanRule(t *testing.T) {
	r := astgreptest.Runner(t)
	dir := t.TempDir()
	rulePath := filepath.Join(dir, "rule.yml")
	write(t, rulePath, loopRule)
	write(t, filepath.Join(dir, "cases", "a.go"), deferInLoop)
	write(t, filepath.Join(dir, "cases", "b.go"), deferInClosure)
	ms, err := r.ScanRule(context.Background(), rulePath, filepath.Join(dir, "cases"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) != 1 || filepath.Base(ms[0].File) != "a.go" || ms[0].Line != 4 {
		t.Fatalf("got %+v", ms)
	}
}

func TestScanRuleRejectsBadKind(t *testing.T) {
	r := astgreptest.Runner(t)
	dir := t.TempDir()
	rulePath := filepath.Join(dir, "rule.yml")
	write(t, rulePath, strings.Replace(loopRule, "kind: defer_statement", "kind: defer_stmt", 1))
	write(t, filepath.Join(dir, "a.go"), deferInLoop)
	_, err := r.ScanRule(context.Background(), rulePath, dir)
	var re *astgrep.RuleError
	if !errors.As(err, &re) || !strings.Contains(re.Message, "defer_stmt") {
		t.Fatalf("err = %v", err)
	}
}
```

- [ ] **Step 11: 运行全部测试，确认通过且没有被跳过**

Run: `go test -v ./internal/astgrep/... 2>&1 | Select-String -Pattern "SKIP|FAIL|ok"`（Linux 用 `grep -E "SKIP|FAIL|ok"`）
Expected: 没有 `SKIP`、`FAIL`，最后是 `ok`

- [ ] **Step 12: Commit**

```bash
git add internal/astgrep
git commit -m "feat(astgrep): wrap ast-grep CLI for AST dump and rule scan"
```

---

### Task 4: 规则拼装与测试文件

**Files:**
- Create: `internal/rule/rule.go`、`internal/rule/tests.go`
- Test: `internal/rule/rule_test.go`

**Interfaces:**
- Produces:
  - `type Meta struct { ID, Language, Severity, Message string }`、`(Meta).Validate() Problems`
  - `type Problems []string`（实现 `error`）
  - `rule.ValidID(id string) bool`、`rule.ValidSeverity(s string) bool`
  - `rule.Assemble(meta Meta, body string) (string, error)`：失败时 `error` 的具体类型是 `Problems`
  - `type TestFile struct { ID string; Valid, Invalid []string }`、`rule.MarshalTests(tf TestFile) (string, error)`

- [ ] **Step 1: 写失败的测试 `internal/rule/rule_test.go`**

```go
package rule_test

import (
	"errors"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/victorljii/vicruleforge/internal/rule"
)

var meta = rule.Meta{ID: "t", Language: "go", Severity: "warning", Message: "m"}

func withID(id string) rule.Meta {
	m := meta
	m.ID = id
	return m
}

func withSeverity(s string) rule.Meta {
	m := meta
	m.Severity = s
	return m
}

func TestAssemble(t *testing.T) {
	body := "rule:\n  kind: defer_statement\nconstraints:\n  A:\n    regex: ^x$\n"
	out, err := rule.Assemble(meta, body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "id: t\nlanguage: go\nseverity: warning\nmessage: m\nrule:\n") {
		t.Fatalf("输出：\n%s", out)
	}
	var m map[string]any
	if err := yaml.Unmarshal([]byte(out), &m); err != nil {
		t.Fatal(err)
	}
	if m["rule"].(map[string]any)["kind"] != "defer_statement" {
		t.Fatalf("rule 丢失：%v", m)
	}
}

func TestAssembleProblems(t *testing.T) {
	tests := []struct {
		name string
		meta rule.Meta
		body string
		want string
	}{
		{"禁止 fix", meta, "rule:\n  kind: x\nfix: y\n", "不允许使用 fix"},
		{"未知字段", meta, "rule:\n  kind: x\nfoo: 1\n", "出现了 foo"},
		{"缺少 rule", meta, "constraints: {}\n", "缺少 rule"},
		{"rule 不是映射", meta, "rule: x\n", "rule 必须是一个映射"},
		{"YAML 不合法", meta, "rule: [\n", "不是合法 YAML"},
		{"空主体", meta, "", "必须是一个 YAML 映射"},
		{"ID 不合法", withID("Bad ID"), "rule:\n  kind: x\n", "规则 ID"},
		{"级别不合法", withSeverity("fatal"), "rule:\n  kind: x\n", "severity"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := rule.Assemble(tt.meta, tt.body)
			var p rule.Problems
			if !errors.As(err, &p) || !strings.Contains(p.Error(), tt.want) {
				t.Fatalf("err = %v，应包含 %q", err, tt.want)
			}
		})
	}
}

func TestMarshalTests(t *testing.T) {
	tf := rule.TestFile{
		ID:      "t",
		Valid:   []string{"package p\n\nfunc f() {}\n"},
		Invalid: []string{"package p\n\nfunc g() {\n\tdefer x()\n}\n"},
	}
	out, err := rule.MarshalTests(tf)
	if err != nil {
		t.Fatal(err)
	}
	var back rule.TestFile
	if err := yaml.Unmarshal([]byte(out), &back); err != nil {
		t.Fatal(err)
	}
	if back.ID != tf.ID || back.Valid[0] != tf.Valid[0] || back.Invalid[0] != tf.Invalid[0] {
		t.Fatalf("往返不一致：\n%s", out)
	}
}
```

- [ ] **Step 2: 运行测试，确认失败**

Run: `go test ./internal/rule/`
Expected: 编译失败，`undefined: rule.Meta`

- [ ] **Step 3: 写 `internal/rule/rule.go`**

```go
// Package rule 负责拼装、校验 ast-grep 规则文件，以及生成测试文件。
package rule

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

type Meta struct {
	ID       string
	Language string
	Severity string
	Message  string
}

type Problems []string

func (p Problems) Error() string { return strings.Join(p, "；") }

var (
	idPattern     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	severities    = map[string]bool{"error": true, "warning": true, "info": true, "hint": true}
	bodyKeys      = map[string]bool{"rule": true, "constraints": true, "utils": true}
	forbiddenKeys = map[string]bool{"fix": true, "transform": true, "rewriters": true}
)

func ValidID(id string) bool { return idPattern.MatchString(id) }

func ValidSeverity(s string) bool { return severities[s] }

func (m Meta) Validate() Problems {
	var p Problems
	if !ValidID(m.ID) {
		p = append(p, fmt.Sprintf("规则 ID %q 只能包含小写字母、数字和连字符，且以字母或数字开头", m.ID))
	}
	if m.Language == "" {
		p = append(p, "缺少 language")
	}
	if !ValidSeverity(m.Severity) {
		p = append(p, fmt.Sprintf("severity %q 必须是 error、warning、info、hint 之一", m.Severity))
	}
	if strings.TrimSpace(m.Message) == "" {
		p = append(p, "缺少 message")
	}
	return p
}

// Assemble 把规则主体（只含 rule、constraints、utils）和元信息拼成完整的规则文件。
func Assemble(meta Meta, body string) (string, error) {
	problems := meta.Validate()
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(body), &doc); err != nil {
		return "", append(problems, "规则主体不是合法 YAML："+err.Error())
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return "", append(problems, "规则主体必须是一个 YAML 映射")
	}
	m := doc.Content[0]
	hasRule := false
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i].Value, m.Content[i+1]
		switch {
		case forbiddenKeys[k]:
			problems = append(problems, fmt.Sprintf("v0.1 不允许使用 %s", k))
		case !bodyKeys[k]:
			problems = append(problems, fmt.Sprintf("规则主体只能包含 rule、constraints、utils，出现了 %s", k))
		case k == "rule":
			hasRule = true
			if v.Kind != yaml.MappingNode {
				problems = append(problems, "rule 必须是一个映射")
			}
		}
	}
	if !hasRule {
		problems = append(problems, "缺少 rule")
	}
	if len(problems) > 0 {
		return "", problems
	}
	out := &yaml.Node{Kind: yaml.MappingNode}
	for _, kv := range [][2]string{
		{"id", meta.ID}, {"language", meta.Language},
		{"severity", meta.Severity}, {"message", meta.Message},
	} {
		out.Content = append(out.Content, str(kv[0]), str(kv[1]))
	}
	out.Content = append(out.Content, m.Content...)
	return encode(out)
}

func str(s string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s}
}

func encode(v any) (string, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	if err := enc.Close(); err != nil {
		return "", err
	}
	return buf.String(), nil
}
```

- [ ] **Step 4: 写 `internal/rule/tests.go`**

```go
package rule

// TestFile 对应 ast-grep 的 rule-tests/<id>-test.yml。
type TestFile struct {
	ID      string   `yaml:"id"`
	Valid   []string `yaml:"valid"`
	Invalid []string `yaml:"invalid"`
}

func MarshalTests(tf TestFile) (string, error) { return encode(tf) }
```

- [ ] **Step 5: 运行测试，确认通过**

Run: `go test ./internal/rule/`
Expected: `ok`

- [ ] **Step 6: Commit**

```bash
git add internal/rule
git commit -m "feat(rule): assemble and validate ast-grep rule files"
```

---

### Task 5: Session、示例准备与校验阶段

**Files:**
- Create: `internal/stages/session.go`、`internal/stages/prepare.go`、`internal/stages/inspect.go`、`internal/stages/verify.go`
- Test: `internal/stages/fake_test.go`、`internal/stages/verify_test.go`、`internal/stages/prepare_test.go`

**Interfaces:**
- Consumes: `lang.Language`（Task 2）、`astgrep.Match`、`astgrep.RuleError`（Task 3）、`rule.Meta`、`rule.Assemble`、`rule.Problems`（Task 4）
- Produces:
  - `type Origin string`：`OriginUser`、`OriginModel`、`OriginFeedback`；`type Expect string`：`ExpectInvalid`、`ExpectValid`
  - `type Case struct { Name string; Origin Origin; Expect Expect; Code, AST string }`
  - `type FailureKind string`：`Missing`、`Noisy`；`type Failure struct { Case string; Kind FailureKind; Hits int }`
  - `type Attempt struct { RuleBody, RuleYAML string; Problems []string; Failures []Failure }`、`(*Attempt).Passed() bool`
  - `type AstGrep interface { DumpAST(ctx, langID, code string) (string, error); ScanRule(ctx, rulePath string, paths ...string) ([]astgrep.Match, error) }`
  - `type Deps struct { LLM llm.Client; AstGrep AstGrep; Lang lang.Language }`（`LLM` 字段在 Task 8 起使用，本任务先声明）
  - `type Session struct { Spec string; Meta rule.Meta; Triage TriageResult; Cases []*Case; RuleBody, Rationale string; Attempts []Attempt; WorkDir string; Warnings []string }`
  - `(*Session).AddCase(origin Origin, expect Expect, code string) *Case`、`(*Session).Case(name string) *Case`、`(*Session).Codes(expect Expect, origins ...Origin) []string`、`(*Session).LastAttempt() *Attempt`
  - `stages.Prepare(d *Deps, s *Session, bad, good []string) error`
  - `stages.Inspect(ctx, d *Deps, s *Session) error`
  - `stages.Verify(ctx, d *Deps, s *Session) (*Attempt, error)`

`Session` 引用的 `TriageResult` 和 `Deps` 里的 `llm.Client` 分别在 Task 8 和 Task 7 定义。为了让本任务能独立编译，本任务先在 `session.go` 里放一个最小的 `TriageResult` 定义，Task 8 把它移到 `triage.go` 并补全字段；`llm` 包在 Task 7 之前还不存在，所以本任务的 `Deps` 先不含 `LLM` 字段，Task 8 加上。

- [ ] **Step 1: 写测试替身 `internal/stages/fake_test.go`**

```go
package stages_test

import (
	"context"

	"github.com/victorljii/vicruleforge/internal/astgrep"
)

type fakeAstGrep struct {
	tree    string
	matches []astgrep.Match
	err     error
	dumped  []string
	scans   int
}

func (f *fakeAstGrep) DumpAST(_ context.Context, _, code string) (string, error) {
	f.dumped = append(f.dumped, code)
	return f.tree, nil
}

func (f *fakeAstGrep) ScanRule(context.Context, string, ...string) ([]astgrep.Match, error) {
	f.scans++
	return f.matches, f.err
}
```

- [ ] **Step 2: 写失败的测试 `internal/stages/prepare_test.go`**

```go
package stages_test

import (
	"context"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/lang/golang"
	"github.com/victorljii/vicruleforge/internal/stages"
)

func TestPrepareNormalizesAndNamesCases(t *testing.T) {
	d := &stages.Deps{Lang: golang.New()}
	s := &stages.Session{}
	if err := stages.Prepare(d, s, []string{"defer x()", "go f()"}, []string{"x()"}); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range s.Cases {
		names = append(names, c.Name)
	}
	if got := strings.Join(names, ","); got != "user-invalid-1,user-invalid-2,user-valid-1" {
		t.Fatalf("names = %s", got)
	}
	if !strings.HasPrefix(s.Cases[0].Code, "package p\n") {
		t.Fatalf("没有补全：%q", s.Cases[0].Code)
	}
}

func TestPrepareRejectsBrokenExample(t *testing.T) {
	d := &stages.Deps{Lang: golang.New()}
	err := stages.Prepare(d, &stages.Session{}, nil, []string{"func f( {"})
	if err == nil || !strings.Contains(err.Error(), "第 1 个合规示例") {
		t.Fatalf("err = %v", err)
	}
}

func TestInspectDumpsOnlyUserCases(t *testing.T) {
	ag := &fakeAstGrep{tree: "source_file\n"}
	d := &stages.Deps{Lang: golang.New(), AstGrep: ag}
	s := &stages.Session{}
	s.AddCase(stages.OriginUser, stages.ExpectInvalid, "package p\n")
	s.AddCase(stages.OriginModel, stages.ExpectValid, "package q\n")
	if err := stages.Inspect(context.Background(), d, s); err != nil {
		t.Fatal(err)
	}
	if s.Cases[0].AST != "source_file\n" || s.Cases[1].AST != "" || len(ag.dumped) != 1 {
		t.Fatalf("cases = %+v, dumped = %v", s.Cases, ag.dumped)
	}
}
```

- [ ] **Step 3: 写失败的测试 `internal/stages/verify_test.go`**

```go
package stages_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/astgrep"
	"github.com/victorljii/vicruleforge/internal/lang/golang"
	"github.com/victorljii/vicruleforge/internal/rule"
	"github.com/victorljii/vicruleforge/internal/stages"
)

func newSession(t *testing.T, body string) *stages.Session {
	t.Helper()
	s := &stages.Session{
		Meta:     rule.Meta{ID: "t", Language: "go", Severity: "warning", Message: "m"},
		RuleBody: body,
		WorkDir:  t.TempDir(),
	}
	s.AddCase(stages.OriginUser, stages.ExpectInvalid, "package p\n")
	s.AddCase(stages.OriginUser, stages.ExpectValid, "package p\n")
	return s
}

func TestVerifyClassifiesFailures(t *testing.T) {
	file := filepath.Join("somewhere", "cases", "user-valid-1.go")
	ag := &fakeAstGrep{matches: []astgrep.Match{{File: file}, {File: file}}}
	d := &stages.Deps{Lang: golang.New(), AstGrep: ag}
	s := newSession(t, "rule:\n  kind: defer_statement\n")
	a, err := stages.Verify(context.Background(), d, s)
	if err != nil {
		t.Fatal(err)
	}
	want := []stages.Failure{
		{Case: "user-invalid-1", Kind: stages.Missing},
		{Case: "user-valid-1", Kind: stages.Noisy, Hits: 2},
	}
	if a.Passed() || len(a.Failures) != 2 || a.Failures[0] != want[0] || a.Failures[1] != want[1] {
		t.Fatalf("failures = %+v", a.Failures)
	}
	if len(s.Attempts) != 1 || !strings.Contains(s.Attempts[0].RuleYAML, "id: t") {
		t.Fatalf("attempts = %+v", s.Attempts)
	}
}

func TestVerifyReportsAssembleProblemsWithoutScanning(t *testing.T) {
	ag := &fakeAstGrep{}
	d := &stages.Deps{Lang: golang.New(), AstGrep: ag}
	a, err := stages.Verify(context.Background(), d, newSession(t, "fix: x\n"))
	if err != nil {
		t.Fatal(err)
	}
	if a.Passed() || len(a.Problems) == 0 || ag.scans != 0 {
		t.Fatalf("attempt = %+v, scans = %d", a, ag.scans)
	}
}

func TestVerifyTurnsRuleErrorIntoProblem(t *testing.T) {
	ag := &fakeAstGrep{err: &astgrep.RuleError{Message: "Kind `x` is invalid."}}
	d := &stages.Deps{Lang: golang.New(), AstGrep: ag}
	a, err := stages.Verify(context.Background(), d, newSession(t, "rule:\n  kind: x\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Problems) != 1 || !strings.Contains(a.Problems[0], "Kind `x` is invalid.") {
		t.Fatalf("problems = %v", a.Problems)
	}
}
```

- [ ] **Step 4: 运行测试，确认失败**

Run: `go test ./internal/stages/`
Expected: 编译失败，`undefined: stages.Deps` 等

- [ ] **Step 5: 写 `internal/stages/session.go`**

```go
// Package stages 实现流水线的各个阶段。每个阶段只读写 Session。
package stages

import (
	"context"
	"fmt"

	"github.com/victorljii/vicruleforge/internal/astgrep"
	"github.com/victorljii/vicruleforge/internal/lang"
	"github.com/victorljii/vicruleforge/internal/rule"
)

type Origin string

const (
	OriginUser     Origin = "user"
	OriginModel    Origin = "model"
	OriginFeedback Origin = "feedback"
)

type Expect string

const (
	ExpectInvalid Expect = "invalid"
	ExpectValid   Expect = "valid"
)

type Case struct {
	Name   string `json:"name"`
	Origin Origin `json:"origin"`
	Expect Expect `json:"expect"`
	Code   string `json:"code"`
	AST    string `json:"ast,omitempty"`
}

type FailureKind string

const (
	Missing FailureKind = "missing"
	Noisy   FailureKind = "noisy"
)

type Failure struct {
	Case string      `json:"case"`
	Kind FailureKind `json:"kind"`
	Hits int         `json:"hits,omitempty"`
}

type Attempt struct {
	RuleBody string    `json:"rule_body"`
	RuleYAML string    `json:"rule_yaml,omitempty"`
	Problems []string  `json:"problems,omitempty"`
	Failures []Failure `json:"failures,omitempty"`
}

func (a *Attempt) Passed() bool { return len(a.Problems) == 0 && len(a.Failures) == 0 }

type AstGrep interface {
	DumpAST(ctx context.Context, langID, code string) (string, error)
	ScanRule(ctx context.Context, rulePath string, paths ...string) ([]astgrep.Match, error)
}

type Deps struct {
	AstGrep AstGrep
	Lang    lang.Language
}

// TriageResult 是分诊阶段的结论。
type TriageResult struct {
	Verdict string `json:"verdict"`
}

type Session struct {
	Spec      string
	Meta      rule.Meta
	Triage    TriageResult
	Cases     []*Case
	RuleBody  string
	Rationale string
	Attempts  []Attempt
	WorkDir   string
	Warnings  []string
}

// AddCase 追加用例，名字形如 user-invalid-1，同来源同期望的用例依次编号。
func (s *Session) AddCase(origin Origin, expect Expect, code string) *Case {
	n := 1
	for _, c := range s.Cases {
		if c.Origin == origin && c.Expect == expect {
			n++
		}
	}
	name := fmt.Sprintf("%s-%s-%d", origin, expect, n)
	c := &Case{Name: name, Origin: origin, Expect: expect, Code: code}
	s.Cases = append(s.Cases, c)
	return c
}

func (s *Session) Case(name string) *Case {
	for _, c := range s.Cases {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// Codes 返回期望为 expect 的用例代码；给了 origins 时只取这些来源。
func (s *Session) Codes(expect Expect, origins ...Origin) []string {
	var out []string
	for _, c := range s.Cases {
		if c.Expect == expect && (len(origins) == 0 || containsOrigin(origins, c.Origin)) {
			out = append(out, c.Code)
		}
	}
	return out
}

func containsOrigin(origins []Origin, o Origin) bool {
	for _, x := range origins {
		if x == o {
			return true
		}
	}
	return false
}

func (s *Session) LastAttempt() *Attempt {
	if len(s.Attempts) == 0 {
		return nil
	}
	return &s.Attempts[len(s.Attempts)-1]
}

func (s *Session) addAttempt(a Attempt) *Attempt {
	s.Attempts = append(s.Attempts, a)
	return s.LastAttempt()
}
```

- [ ] **Step 6: 写 `internal/stages/prepare.go`**

```go
package stages

import "fmt"

// Prepare 补全并检查用户示例，加入用例集。
func Prepare(d *Deps, s *Session, bad, good []string) error {
	if err := addUserCases(d, s, ExpectInvalid, bad); err != nil {
		return err
	}
	return addUserCases(d, s, ExpectValid, good)
}

func addUserCases(d *Deps, s *Session, expect Expect, srcs []string) error {
	label := map[Expect]string{ExpectInvalid: "违规", ExpectValid: "合规"}[expect]
	for i, src := range srcs {
		code, err := d.Lang.Normalize(src)
		if err != nil {
			return fmt.Errorf("第 %d 个%s示例无法解析：%w", i+1, label, err)
		}
		s.AddCase(OriginUser, expect, code)
	}
	return nil
}
```

- [ ] **Step 7: 写 `internal/stages/inspect.go`**

```go
package stages

import (
	"context"
	"fmt"
)

// Inspect 为每个用户用例导出语法树。
func Inspect(ctx context.Context, d *Deps, s *Session) error {
	for _, c := range s.Cases {
		if c.Origin != OriginUser {
			continue
		}
		if err := ensureAST(ctx, d, c); err != nil {
			return err
		}
	}
	return nil
}

func ensureAST(ctx context.Context, d *Deps, c *Case) error {
	if c.AST != "" {
		return nil
	}
	tree, err := d.AstGrep.DumpAST(ctx, d.Lang.ID(), c.Code)
	if err != nil {
		return fmt.Errorf("导出用例 %s 的语法树失败：%w", c.Name, err)
	}
	c.AST = tree
	return nil
}
```

- [ ] **Step 8: 写 `internal/stages/verify.go`**

```go
package stages

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/victorljii/vicruleforge/internal/astgrep"
	"github.com/victorljii/vicruleforge/internal/rule"
)

// Verify 拼装当前规则并逐条判定用例，把结果追加到 s.Attempts。
// 规则本身有问题时记为 Problems，不返回错误；只有环境问题才返回错误。
func Verify(ctx context.Context, d *Deps, s *Session) (*Attempt, error) {
	a := Attempt{RuleBody: s.RuleBody}
	yml, err := rule.Assemble(s.Meta, s.RuleBody)
	var problems rule.Problems
	if errors.As(err, &problems) {
		a.Problems = problems
		return s.addAttempt(a), nil
	}
	if err != nil {
		return nil, err
	}
	a.RuleYAML = yml

	dir := filepath.Join(s.WorkDir, fmt.Sprintf("attempt-%d", len(s.Attempts)+1))
	casesDir := filepath.Join(dir, "cases")
	if err := os.MkdirAll(casesDir, 0o755); err != nil {
		return nil, err
	}
	rulePath := filepath.Join(dir, "rule.yml")
	if err := os.WriteFile(rulePath, []byte(yml), 0o644); err != nil {
		return nil, err
	}
	ext := d.Lang.Extensions()[0]
	for _, c := range s.Cases {
		if err := os.WriteFile(filepath.Join(casesDir, c.Name+ext), []byte(c.Code), 0o644); err != nil {
			return nil, err
		}
	}

	matches, err := d.AstGrep.ScanRule(ctx, rulePath, casesDir)
	var ruleErr *astgrep.RuleError
	if errors.As(err, &ruleErr) {
		a.Problems = []string{ruleErr.Error()}
		return s.addAttempt(a), nil
	}
	if err != nil {
		return nil, err
	}
	hits := map[string]int{}
	for _, m := range matches {
		hits[strings.TrimSuffix(filepath.Base(m.File), ext)]++
	}
	for _, c := range s.Cases {
		h := hits[c.Name]
		switch {
		case c.Expect == ExpectInvalid && h == 0:
			a.Failures = append(a.Failures, Failure{Case: c.Name, Kind: Missing})
		case c.Expect == ExpectValid && h > 0:
			a.Failures = append(a.Failures, Failure{Case: c.Name, Kind: Noisy, Hits: h})
		}
	}
	return s.addAttempt(a), nil
}
```

- [ ] **Step 9: 运行测试，确认通过**

Run: `go test ./internal/stages/`
Expected: `ok`

- [ ] **Step 10: Commit**

```bash
git add internal/stages
git commit -m "feat(stages): add session, example preparation and verify stage"
```

---

### Task 6: 评测用例与标准规则验证

**Files:**
- Create: `internal/evalset/evalset.go`、`testdata/eval/go/` 下 4 个用例目录（文件见下）
- Test: `internal/evalset/golden_test.go`

**Interfaces:**
- Consumes: `stages.Verify`、`stages.Session`、`stages.Deps`（Task 5）、`golang.New`（Task 2）、`astgreptest.Runner`（Task 3）
- Produces: `type evalset.Case struct { Name, Spec, GoldenBody string; Bad, Good, HoldoutInvalid, HoldoutValid []string }`、`evalset.Load(dir string) ([]Case, error)`

每个用例目录的结构：`spec.md`（规范原文）、`bad.go`（交给工具的违规示例）、`good.go`（交给工具的合规示例）、`golden.yml`（手写的标准规则主体）、`holdout/invalid/*.go` 和 `holdout/valid/*.go`（隐藏用例，以后的评测脚本不会给模型看）。4 条标准规则都已在 `ast-grep` 0.51.3 上实测通过。`testdata` 目录会被 Go 工具链忽略，里面的 `.go` 文件不参与编译。

- [ ] **Step 1: 写用例 `testdata/eval/go/no-defer-in-loop/`**

`spec.md`：

```markdown
for 循环体里禁止直接 defer：defer 要等函数返回才执行，资源会在整个循环结束前一直占用。应把循环体抽成函数或匿名函数。
```

`bad.go`：

```go
package p

func f(paths []string) {
	for _, p := range paths {
		f, _ := os.Open(p)
		defer f.Close()
	}
}
```

`good.go`：

```go
package p

func f(paths []string) {
	for _, p := range paths {
		func() {
			f, _ := os.Open(p)
			defer f.Close()
		}()
	}
}
```

`golden.yml`：

```yaml
rule:
  kind: defer_statement
  inside:
    kind: for_statement
    stopBy:
      kind: func_literal
```

`holdout/invalid/nested-if.go`：

```go
package p

func f() {
	for i := 0; i < 3; i++ {
		if i > 1 {
			defer x()
		}
	}
}
```

`holdout/valid/defer-before-loop.go`：

```go
package p

func f() {
	defer x()
	for {
		break
	}
}
```

- [ ] **Step 2: 写用例 `testdata/eval/go/no-fmt-println/`**

`spec.md`：

```markdown
禁止使用 fmt.Println 输出日志，请改用项目的日志库。
```

`bad.go`：

```go
package p

func f(a, b int) {
	fmt.Println("sum", a+b)
}
```

`good.go`：

```go
package p

func f() {
	log.Println("x")
	_ = fmt.Sprintf("%d", 1)
}
```

`golden.yml`：

```yaml
rule:
  pattern:
    context: func _() { fmt.Println($$$ARGS) }
    selector: call_expression
```

`holdout/invalid/no-args.go`：

```go
package p

func f() {
	fmt.Println()
}
```

`holdout/invalid/one-arg-in-loop.go`：

```go
package p

func f(items []string) {
	for _, it := range items {
		fmt.Println(it)
	}
}
```

`holdout/valid/printf.go`：

```go
package p

func f() {
	fmt.Printf("%d\n", 1)
}
```

- [ ] **Step 3: 写用例 `testdata/eval/go/use-errorf/`**

`spec.md`：

```markdown
不要写 errors.New(fmt.Sprintf(...))，应直接用 fmt.Errorf。
```

`bad.go`：

```go
package p

func f(id int) error {
	return errors.New(fmt.Sprintf("bad id %d", id))
}
```

`good.go`：

```go
package p

func f(id int) error {
	return fmt.Errorf("bad id %d", id)
}
```

`golden.yml`：

```yaml
rule:
  pattern:
    context: func _() { errors.New(fmt.Sprintf($$$ARGS)) }
    selector: call_expression
```

`holdout/invalid/assign.go`：

```go
package p

func f(a string, b error) error {
	err := errors.New(fmt.Sprintf("%s: %v", a, b))
	return err
}
```

`holdout/valid/plain.go`：

```go
package p

func f() error {
	return errors.New("plain")
}
```

- [ ] **Step 4: 写用例 `testdata/eval/go/no-ioutil/`**

`spec.md`：

```markdown
io/ioutil 包已废弃，禁止调用其中的函数，改用 io 和 os 包里的对应函数。
```

`bad.go`：

```go
package p

func f() {
	b, _ := ioutil.ReadFile("a")
	_ = b
}
```

`good.go`：

```go
package p

func f() {
	b, _ := os.ReadFile("a")
	_ = b
}
```

`golden.yml`：

```yaml
rule:
  pattern:
    context: func _() { ioutil.$FUNC($$$ARGS) }
    selector: call_expression
```

`holdout/invalid/write.go`：

```go
package p

func f() {
	_ = ioutil.WriteFile("a", nil, 0o644)
}
```

`holdout/valid/readall.go`：

```go
package p

func f(r io.Reader) {
	b, _ := io.ReadAll(r)
	_ = b
}
```

- [ ] **Step 5: 写失败的测试 `internal/evalset/golden_test.go`**

```go
package evalset_test

import (
	"context"
	"testing"

	"github.com/victorljii/vicruleforge/internal/astgrep/astgreptest"
	"github.com/victorljii/vicruleforge/internal/evalset"
	"github.com/victorljii/vicruleforge/internal/lang/golang"
	"github.com/victorljii/vicruleforge/internal/rule"
	"github.com/victorljii/vicruleforge/internal/stages"
)

const goCases = "../../testdata/eval/go"

func TestLoad(t *testing.T) {
	cases, err := evalset.Load(goCases)
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 4 {
		t.Fatalf("读到 %d 个用例", len(cases))
	}
	for _, c := range cases {
		if c.Spec == "" || len(c.Bad) == 0 || c.GoldenBody == "" || len(c.HoldoutInvalid) == 0 {
			t.Errorf("用例 %s 不完整：%+v", c.Name, c)
		}
	}
}

// 标准规则必须通过所有示例和隐藏用例，证明这些用例确实能写成 ast-grep 规则。
func TestGoldenRulesPass(t *testing.T) {
	d := &stages.Deps{AstGrep: astgreptest.Runner(t), Lang: golang.New()}
	cases, err := evalset.Load(goCases)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			s := &stages.Session{
				Meta:     rule.Meta{ID: c.Name, Language: "go", Severity: "warning", Message: "m"},
				RuleBody: c.GoldenBody,
				WorkDir:  t.TempDir(),
			}
			bad := append(append([]string{}, c.Bad...), c.HoldoutInvalid...)
			good := append(append([]string{}, c.Good...), c.HoldoutValid...)
			if err := stages.Prepare(d, s, bad, good); err != nil {
				t.Fatal(err)
			}
			a, err := stages.Verify(context.Background(), d, s)
			if err != nil {
				t.Fatal(err)
			}
			if !a.Passed() {
				t.Fatalf("problems = %v, failures = %+v", a.Problems, a.Failures)
			}
		})
	}
}
```

- [ ] **Step 6: 运行测试，确认失败**

Run: `go test ./internal/evalset/`
Expected: 编译失败，`undefined: evalset.Load`

- [ ] **Step 7: 写 `internal/evalset/evalset.go`**

```go
// Package evalset 读取 testdata/eval/<lang>/ 下的评测用例。
package evalset

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Case struct {
	Name           string
	Spec           string
	GoldenBody     string
	Bad            []string
	Good           []string
	HoldoutInvalid []string
	HoldoutValid   []string
}

// Load 把 dir 下的每个子目录读成一个用例，按名字排序。
func Load(dir string) ([]Case, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var cases []Case
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		c, err := loadCase(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("读取用例 %s 失败：%w", e.Name(), err)
		}
		cases = append(cases, c)
	}
	sort.Slice(cases, func(i, j int) bool { return cases[i].Name < cases[j].Name })
	return cases, nil
}

func loadCase(dir string) (Case, error) {
	c := Case{Name: filepath.Base(dir)}
	var err error
	if c.Spec, err = readText(filepath.Join(dir, "spec.md")); err != nil {
		return c, err
	}
	if c.GoldenBody, err = readText(filepath.Join(dir, "golden.yml")); err != nil {
		return c, err
	}
	groups := []struct {
		dst  *[]string
		glob string
	}{
		{&c.Bad, filepath.Join(dir, "bad*.go")},
		{&c.Good, filepath.Join(dir, "good*.go")},
		{&c.HoldoutInvalid, filepath.Join(dir, "holdout", "invalid", "*.go")},
		{&c.HoldoutValid, filepath.Join(dir, "holdout", "valid", "*.go")},
	}
	for _, g := range groups {
		if *g.dst, err = readGlob(g.glob); err != nil {
			return c, err
		}
	}
	if c.Spec == "" || len(c.Bad) == 0 {
		return c, fmt.Errorf("缺少 spec.md 或 bad*.go")
	}
	return c, nil
}

func readText(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(strings.ReplaceAll(string(b), "\r\n", "\n")), nil
}

func readGlob(pattern string) ([]string, error) {
	paths, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	var out []string
	for _, p := range paths {
		s, err := readText(p)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}
```

- [ ] **Step 8: 运行测试，确认通过且没有被跳过**

Run: `go test -v ./internal/evalset/`
Expected: `TestLoad` 和 `TestGoldenRulesPass` 的 4 个子测试都是 `PASS`，没有 `SKIP`

- [ ] **Step 9: Commit**

```bash
git add internal/evalset testdata
git commit -m "test(evalset): add Go eval cases with verified golden rules"
```

---

### Task 7: 模型客户端

**Files:**
- Create: `internal/llm/llm.go`、`internal/llm/openai.go`、`internal/llm/scripted.go`
- Test: `internal/llm/openai_test.go`、`internal/llm/scripted_test.go`

**Interfaces:**
- Produces:
  - `type Message struct { Role, Content string }`
  - `type Request struct { Stage, System string; Messages []Message; SchemaName string; Schema json.RawMessage }`
  - `type Usage struct { PromptTokens, CompletionTokens int }`、`type Response struct { Content string; Usage Usage }`
  - `type Client interface { Complete(ctx context.Context, req Request) (Response, error) }`
  - `llm.Observe(c Client, fn func(Request, Response, error, time.Duration)) Client`
  - `llm.NewOpenAI(baseURL, apiKey, model string) *OpenAI`（字段 `MaxRetries int`、`Backoff func(n int) time.Duration` 可在测试里改）
  - `type HTTPError struct { Status int; Body string }`
  - `llm.NewScripted() *Scripted`、`(*Scripted).Add(stage string, contents ...string) *Scripted`、字段 `Requests []Request`

- [ ] **Step 1: 写失败的测试 `internal/llm/openai_test.go`**

```go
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
		_ = json.NewDecoder(r.Body).Decode(&got)
		reply(w, "```json\n{\"ok\":true}\n```")
	}))
	defer srv.Close()

	resp, err := newClient(srv.URL + "/").Complete(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != `{"ok":true}` || resp.Usage.PromptTokens != 10 {
		t.Fatalf("resp = %+v", resp)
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
}

func TestCompleteFallsBackToJSONObject(t *testing.T) {
	var formats []string
	var lastSystem string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got sentRequest
		_ = json.NewDecoder(r.Body).Decode(&got)
		formats = append(formats, got.ResponseFormat.Type)
		lastSystem = got.Messages[0].Content
		if got.ResponseFormat.Type == "json_schema" {
			http.Error(w, `{"error":"response_format json_schema not supported"}`, http.StatusBadRequest)
			return
		}
		reply(w, `{}`)
	}))
	defer srv.Close()
	if _, err := newClient(srv.URL).Complete(context.Background(), req); err != nil {
		t.Fatal(err)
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
```

- [ ] **Step 2: 写失败的测试 `internal/llm/scripted_test.go`**

```go
package llm_test

import (
	"context"
	"testing"

	"github.com/victorljii/vicruleforge/internal/llm"
)

func TestScriptedReturnsInOrderPerStage(t *testing.T) {
	s := llm.NewScripted().Add("a", "1", "2").Add("b", "x")
	ctx := context.Background()
	for _, want := range []struct{ stage, content string }{{"a", "1"}, {"b", "x"}, {"a", "2"}} {
		resp, err := s.Complete(ctx, llm.Request{Stage: want.stage})
		if err != nil || resp.Content != want.content {
			t.Fatalf("%s: %q, %v", want.stage, resp.Content, err)
		}
	}
	if _, err := s.Complete(ctx, llm.Request{Stage: "a"}); err == nil {
		t.Fatal("预设响应用完后应当报错")
	}
	if len(s.Requests) != 4 {
		t.Fatalf("Requests = %d", len(s.Requests))
	}
}
```

- [ ] **Step 3: 运行测试，确认失败**

Run: `go test ./internal/llm/`
Expected: 编译失败，`undefined: llm.NewOpenAI` 等

- [ ] **Step 4: 写 `internal/llm/llm.go`**

```go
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
type Response struct {
	Content string `json:"content"`
	Usage   Usage  `json:"usage"`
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
```

- [ ] **Step 5: 写 `internal/llm/openai.go`**

```go
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type OpenAI struct {
	BaseURL string
	APIKey  string
	Model   string
	HTTP    *http.Client
	// MaxRetries 是遇到 429 或 5xx 时的最大重试次数。
	MaxRetries int
	// Backoff 返回第 n 次重试前的等待时间，n 从 0 开始。
	Backoff func(n int) time.Duration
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

func (e *HTTPError) Error() string {
	body := e.Body
	if len(body) > 500 {
		body = body[:500] + "…"
	}
	return fmt.Sprintf("模型服务返回 %d：%s", e.Status, body)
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
		return Response{}, fmt.Errorf("请求模型服务失败：%w", err)
	}
	defer hresp.Body.Close()
	data, err := io.ReadAll(hresp.Body)
	if err != nil {
		return Response{}, fmt.Errorf("读取模型服务响应失败：%w", err)
	}
	if hresp.StatusCode/100 != 2 {
		return Response{}, &HTTPError{Status: hresp.StatusCode, Body: string(data)}
	}
	var cr chatResponse
	if err := json.Unmarshal(data, &cr); err != nil {
		return Response{}, fmt.Errorf("解析模型服务响应失败：%w", err)
	}
	if len(cr.Choices) == 0 {
		return Response{}, errors.New("模型服务响应里没有 choices")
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
```

- [ ] **Step 6: 写 `internal/llm/scripted.go`**

```go
package llm

import (
	"context"
	"fmt"
	"sync"
)

// Scripted 按阶段依次返回预设响应，并记下收到的请求，用于测试。
type Scripted struct {
	mu        sync.Mutex
	responses map[string][]string
	Requests  []Request
}

func NewScripted() *Scripted { return &Scripted{responses: map[string][]string{}} }

func (s *Scripted) Add(stage string, contents ...string) *Scripted {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.responses[stage] = append(s.responses[stage], contents...)
	return s
}

func (s *Scripted) Complete(_ context.Context, req Request) (Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Requests = append(s.Requests, req)
	q := s.responses[req.Stage]
	if len(q) == 0 {
		return Response{}, fmt.Errorf("Scripted：阶段 %s 没有更多预设响应", req.Stage)
	}
	s.responses[req.Stage] = q[1:]
	return Response{Content: q[0]}, nil
}
```

- [ ] **Step 7: 运行测试，确认通过**

Run: `go test ./internal/llm/`
Expected: `ok`

- [ ] **Step 8: Commit**

```bash
git add internal/llm
git commit -m "feat(llm): add OpenAI-compatible client with retry and schema fallback"
```

---

### Task 8: prompt 模板、分诊阶段与模型调用辅助

**Files:**
- Create: `prompts/prompts.go`、`prompts/triage.tmpl`、`internal/stages/llmcall.go`、`internal/stages/schemas.go`、`internal/stages/triage.go`
- Modify: `internal/stages/session.go`（删除最小版 `TriageResult`；`Deps` 加 `LLM` 字段）
- Test: `prompts/prompts_test.go`、`internal/stages/triage_test.go`、`internal/stages/schemas_test.go`

**Interfaces:**
- Consumes: `llm.Client`、`llm.Request`、`llm.Message`、`llm.Scripted`（Task 7）、`rule.Meta`、`rule.ValidID`、`rule.ValidSeverity`（Task 4）
- Produces:
  - `prompts.Render(name string, data any) (string, error)`
  - `type TriageResult struct { Verdict, Reason string; Limitations []string; RuleID, Severity, Message string }`（JSON 字段 `verdict`、`reason`、`limitations`、`rule_id`、`severity`、`message`）
  - `type Overrides struct { RuleID, Severity string }`
  - `type UnexpressibleError struct { Reason string }`
  - `stages.Triage(ctx, d *Deps, s *Session, o Overrides) error`
  - `Deps` 变为 `struct { LLM llm.Client; AstGrep AstGrep; Lang lang.Language }`
  - 包内：`callJSON(ctx, c llm.Client, req llm.Request, out any, validate func() error) error`、常量 `systemPrompt`、`triageSchema`

- [ ] **Step 1: 修改 `internal/stages/session.go`**

删除最小版 `TriageResult` 的定义（连同它上面的注释）：

```go
// TriageResult 是分诊阶段的结论。
type TriageResult struct {
	Verdict string `json:"verdict"`
}
```

把 `Deps` 改成：

```go
type Deps struct {
	LLM     llm.Client
	AstGrep AstGrep
	Lang    lang.Language
}
```

并在 import 里加上 `"github.com/victorljii/vicruleforge/internal/llm"`。

- [ ] **Step 2: 写 `prompts/triage.tmpl`**

````text
Decide whether this coding convention can be enforced by a single ast-grep rule for {{.Lang}} code.

ast-grep matches syntax trees. It has no type information, no cross-file analysis and no
data-flow analysis. A convention is:
- "expressible" when a syntax pattern can find violations with few false positives;
- "partial" when a syntax pattern finds a useful subset of violations, but some need types,
  data flow or project knowledge;
- "unexpressible" when finding violations needs semantics a syntax tree cannot provide.

<convention>
{{.Spec}}
</convention>
{{range .Bad}}
Violating example:
```{{$.Lang}}
{{.}}```
{{end}}{{range .Good}}
Compliant example:
```{{$.Lang}}
{{.}}```
{{end}}
Return JSON with:
- verdict: "expressible", "partial" or "unexpressible"
- reason: one or two sentences explaining the verdict
- limitations: what the rule will miss or over-report; an empty list when there is nothing
- rule_id: kebab-case id using lowercase letters, digits and hyphens, at most 40 characters
- severity: "error", "warning", "info" or "hint"
- message: one sentence shown to developers when the rule fires, written in the same language
  as the convention
````

- [ ] **Step 3: 写失败的测试 `prompts/prompts_test.go`**

```go
package prompts_test

import (
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/prompts"
)

func TestRenderTriage(t *testing.T) {
	out, err := prompts.Render("triage.tmpl", map[string]any{
		"Lang": "go", "Spec": "禁止 X", "Bad": []string{"package p\n"}, "Good": []string(nil),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"禁止 X", "Violating example:", "```go\npackage p\n```"} {
		if !strings.Contains(out, want) {
			t.Errorf("缺少 %q：\n%s", want, out)
		}
	}
	if strings.Contains(out, "Compliant example:") {
		t.Error("没有合规示例时不应出现 Compliant example")
	}
}

func TestRenderUnknownTemplate(t *testing.T) {
	if _, err := prompts.Render("nope.tmpl", nil); err == nil {
		t.Fatal("不存在的模板应当报错")
	}
}
```

- [ ] **Step 4: 写 `prompts/prompts.go`**

```go
// Package prompts 存放各阶段的 prompt 模板。
package prompts

import (
	"embed"
	"strings"
	"text/template"
)

//go:embed *.tmpl
var files embed.FS

var tmpl = template.Must(template.New("").ParseFS(files, "*.tmpl"))

func Render(name string, data any) (string, error) {
	var b strings.Builder
	if err := tmpl.ExecuteTemplate(&b, name, data); err != nil {
		return "", err
	}
	return b.String(), nil
}
```

- [ ] **Step 5: 运行 prompts 测试，确认通过**

Run: `go test ./prompts/`
Expected: `ok`

- [ ] **Step 6: 写失败的测试 `internal/stages/triage_test.go`**

```go
package stages_test

import (
	"context"
	"errors"
	"strings"
	"testing"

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
	if err := stages.Triage(context.Background(), d, s, stages.Overrides{Severity: "error"}); err != nil {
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
	if len(second) != 3 || second[1].Role != "assistant" || !strings.Contains(second[2].Content, "不合格") {
		t.Fatalf("重试请求 = %+v", second)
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
	err := stages.Triage(context.Background(), d, triageSession(), stages.Overrides{RuleID: "Bad ID"})
	if err == nil || !strings.Contains(err.Error(), "规则 ID") {
		t.Fatalf("err = %v", err)
	}
}
```

- [ ] **Step 7: 写失败的测试 `internal/stages/schemas_test.go`**

```go
package stages

import (
	"encoding/json"
	"testing"
)

func TestSchemasAreValidJSON(t *testing.T) {
	for name, s := range map[string]string{"triage": triageSchema} {
		if !json.Valid([]byte(s)) {
			t.Errorf("%s schema 不是合法 JSON", name)
		}
	}
}
```

- [ ] **Step 8: 运行测试，确认失败**

Run: `go test ./internal/stages/`
Expected: 编译失败，`undefined: stages.Triage`、`undefined: triageSchema`

- [ ] **Step 9: 写 `internal/stages/schemas.go`**

```go
package stages

const triageSchema = `{
  "type": "object",
  "additionalProperties": false,
  "required": ["verdict", "reason", "limitations", "rule_id", "severity", "message"],
  "properties": {
    "verdict": {"type": "string", "enum": ["expressible", "partial", "unexpressible"]},
    "reason": {"type": "string"},
    "limitations": {"type": "array", "items": {"type": "string"}},
    "rule_id": {"type": "string"},
    "severity": {"type": "string", "enum": ["error", "warning", "info", "hint"]},
    "message": {"type": "string"}
  }
}`
```

- [ ] **Step 10: 写 `internal/stages/llmcall.go`**

```go
package stages

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/victorljii/vicruleforge/internal/llm"
)

const systemPrompt = "You write ast-grep rules. Follow the instructions exactly and reply with " +
	"a single JSON object."

// callJSON 调用模型，把输出严格解码到 out 再用 validate 检查。
// 不合格时把错误告诉模型重新请求一次，第二次仍不合格就返回错误。
func callJSON(
	ctx context.Context, c llm.Client, req llm.Request, out any, validate func() error,
) error {
	for attempt := 0; ; attempt++ {
		resp, err := c.Complete(ctx, req)
		if err != nil {
			return fmt.Errorf("%s 阶段调用模型失败：%w", req.Stage, err)
		}
		perr := decodeStrict(resp.Content, out)
		if perr == nil && validate != nil {
			perr = validate()
		}
		if perr == nil {
			return nil
		}
		if attempt == 1 {
			return fmt.Errorf("%s 阶段模型输出不合格：%w", req.Stage, perr)
		}
		retry := "上面的输出不合格：" + perr.Error() + "。请重新输出一个符合 schema 的 JSON 对象，不要输出其他内容。"
		req.Messages = append(req.Messages,
			llm.Message{Role: "assistant", Content: resp.Content},
			llm.Message{Role: "user", Content: retry},
		)
	}
}

func decodeStrict(s string, out any) error {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("JSON 解析失败：%w", err)
	}
	return nil
}
```

- [ ] **Step 11: 写 `internal/stages/triage.go`**

```go
package stages

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/internal/rule"
	"github.com/victorljii/vicruleforge/prompts"
)

type TriageResult struct {
	Verdict     string   `json:"verdict"`
	Reason      string   `json:"reason"`
	Limitations []string `json:"limitations"`
	RuleID      string   `json:"rule_id"`
	Severity    string   `json:"severity"`
	Message     string   `json:"message"`
}

// Overrides 是用户在命令行上指定、优先于模型给出的元信息。
type Overrides struct {
	RuleID   string
	Severity string
}

type UnexpressibleError struct {
	Reason string
}

func (e *UnexpressibleError) Error() string { return "这条规范不能写成 AST 规则：" + e.Reason }

func Triage(ctx context.Context, d *Deps, s *Session, o Overrides) error {
	prompt, err := prompts.Render("triage.tmpl", map[string]any{
		"Lang": d.Lang.ID(),
		"Spec": s.Spec,
		"Bad":  s.Codes(ExpectInvalid, OriginUser),
		"Good": s.Codes(ExpectValid, OriginUser),
	})
	if err != nil {
		return err
	}
	req := llm.Request{
		Stage:      "triage",
		System:     systemPrompt,
		Messages:   []llm.Message{{Role: "user", Content: prompt}},
		SchemaName: "triage",
		Schema:     json.RawMessage(triageSchema),
	}
	var t TriageResult
	if err := callJSON(ctx, d.LLM, req, &t, func() error { return validateTriage(t) }); err != nil {
		return err
	}
	s.Triage = t
	if t.Verdict == "unexpressible" {
		return &UnexpressibleError{Reason: t.Reason}
	}
	s.Meta = rule.Meta{
		ID:       firstNonEmpty(o.RuleID, t.RuleID),
		Language: d.Lang.ID(),
		Severity: firstNonEmpty(o.Severity, t.Severity),
		Message:  t.Message,
	}
	if p := s.Meta.Validate(); len(p) > 0 {
		return fmt.Errorf("规则元信息不合法：%w", p)
	}
	return nil
}

func validateTriage(t TriageResult) error {
	switch t.Verdict {
	case "expressible", "partial":
	case "unexpressible":
		if strings.TrimSpace(t.Reason) == "" {
			return errors.New("reason 不能为空")
		}
		return nil
	default:
		return fmt.Errorf("verdict %q 不合法", t.Verdict)
	}
	var p []string
	if strings.TrimSpace(t.Reason) == "" {
		p = append(p, "reason 不能为空")
	}
	if !rule.ValidID(t.RuleID) {
		p = append(p, fmt.Sprintf("rule_id %q 只能包含小写字母、数字和连字符", t.RuleID))
	}
	if !rule.ValidSeverity(t.Severity) {
		p = append(p, fmt.Sprintf("severity %q 不合法", t.Severity))
	}
	if strings.TrimSpace(t.Message) == "" {
		p = append(p, "message 不能为空")
	}
	if len(p) > 0 {
		return errors.New(strings.Join(p, "；"))
	}
	return nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
```

- [ ] **Step 12: 运行测试，确认通过**

Run: `go test ./internal/stages/ ./prompts/ ./internal/evalset/`
Expected: 全部 `ok`（`evalset` 用到了 `stages.Deps`，确认字段调整没有破坏它）

- [ ] **Step 13: Commit**

```bash
git add prompts internal/stages
git commit -m "feat(stages): add triage stage with strict JSON decoding and one retry"
```

---

### Task 9: 生成阶段与修复阶段

**Files:**
- Create: `prompts/synthesize.tmpl`、`prompts/repair.tmpl`、`internal/stages/synthesize.go`、`internal/stages/repair.go`
- Modify: `internal/stages/schemas.go`（追加两个 schema）、`internal/stages/schemas_test.go`（把新 schema 加进检查）
- Test: `internal/stages/synthesize_test.go`、`internal/stages/repair_test.go`

**Interfaces:**
- Consumes: `callJSON`、`systemPrompt`（Task 8）、`ensureAST`、`Session`、`Attempt`（Task 5）、`prompts.Render`
- Produces:
  - `stages.Synthesize(ctx, d *Deps, s *Session) error`：设置 `s.RuleBody`、`s.Rationale`，把模型补充的用例以 `OriginModel` 加入（最多 8 条，补全失败的丢弃并写入 `s.Warnings`）
  - `stages.Repair(ctx, d *Deps, s *Session) error`：要求最近一次 `Attempt` 失败；只更新 `s.RuleBody`、`s.Rationale`，不改用例
  - 包内：`synthesizeSchema`、`repairSchema`、`type caseView struct { Name string; Invalid bool; Code, AST string; Hits int }`

- [ ] **Step 1: 写 `prompts/synthesize.tmpl`**

````text
Write an ast-grep rule for {{.Lang}} code that enforces this convention.

<convention>
{{.Spec}}
</convention>

Triage verdict: {{.Triage.Verdict}}. {{.Triage.Reason}}
{{range .Triage.Limitations}}- Known limitation: {{.}}
{{end}}
{{.Hints}}

Examples, each with its syntax tree (named nodes only):
{{range .Cases}}
{{if .Invalid}}The rule MUST report this code:{{else}}The rule MUST NOT report this code:{{end}}
```{{$.Lang}}
{{.Code}}```
Syntax tree:
```
{{.AST}}```
{{end}}
Return JSON with:
- rule_body_yaml: YAML containing only the key `rule`, and optionally `constraints` and `utils`.
  Do not include id, language, severity or message; the tool adds them. Do not use fix,
  transform or rewriters.
- rationale: two or three sentences on how the rule works.
- extra_cases: 2 to 6 additional complete {{.Lang}} source files that test the rule. Cover
  variants the examples above do not show. Include both "invalid" cases (must be reported) and
  "valid" cases (must not be reported). Every file must be syntactically valid.
````

- [ ] **Step 2: 写 `prompts/repair.tmpl`**

````text
The ast-grep rule below for {{.Lang}} code does not pass its tests. Fix the rule. The test cases
are fixed and cannot be changed.

<convention>
{{.Spec}}
</convention>

{{.Hints}}

Current rule body:
```yaml
{{.RuleBody}}
```
{{if .Problems}}
The rule was rejected before any case ran:
{{range .Problems}}- {{.}}
{{end}}{{end}}{{range .Failing}}
Case {{.Name}}: {{if .Invalid}}the rule MUST report this code but reported nothing.{{else}}the rule MUST NOT report this code but reported it {{.Hits}} time(s).{{end}}
```{{$.Lang}}
{{.Code}}```
Syntax tree:
```
{{.AST}}```
{{end}}
Return JSON with:
- rule_body_yaml: the corrected YAML, containing only `rule`, and optionally `constraints` and
  `utils`.
- rationale: what you changed and why, in two or three sentences.
````

- [ ] **Step 3: 写失败的测试 `internal/stages/synthesize_test.go`**

```go
package stages_test

import (
	"context"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/lang/golang"
	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/internal/stages"
)

const synthOut = `{"rule_body_yaml":"rule:\n  kind: defer_statement\n","rationale":"r",` +
	`"extra_cases":[{"expect":"invalid","code":"for {\n\tdefer x()\n}"},` +
	`{"expect":"valid","code":"x()"},{"expect":"valid","code":"func f( {"}]}`

func TestSynthesize(t *testing.T) {
	sc := llm.NewScripted().Add("synthesize", synthOut)
	d := &stages.Deps{LLM: sc, Lang: golang.New(), AstGrep: &fakeAstGrep{}}
	s := triageSession()
	s.Cases[0].AST = "source_file (0,0)-(2,12)\n"
	s.Triage = stages.TriageResult{Verdict: "partial", Reason: "r", Limitations: []string{"看不到类型"}}
	if err := stages.Synthesize(context.Background(), d, s); err != nil {
		t.Fatal(err)
	}
	if s.RuleBody != "rule:\n  kind: defer_statement\n" || s.Rationale != "r" {
		t.Fatalf("body = %q", s.RuleBody)
	}
	var names []string
	for _, c := range s.Cases {
		names = append(names, c.Name)
	}
	if got := strings.Join(names, ","); got != "user-invalid-1,model-invalid-1,model-valid-1" {
		t.Fatalf("names = %s", got)
	}
	if len(s.Warnings) != 1 || !strings.Contains(s.Warnings[0], "第 3 条") {
		t.Fatalf("warnings = %v", s.Warnings)
	}
	prompt := sc.Requests[0].Messages[0].Content
	wants := []string{
		"MUST report", "source_file (0,0)-(2,12)", "看不到类型", "type_conversion_expression",
	}
	for _, want := range wants {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt 缺少 %q", want)
		}
	}
}
```

- [ ] **Step 4: 写失败的测试 `internal/stages/repair_test.go`**

```go
package stages_test

import (
	"context"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/lang/golang"
	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/internal/stages"
)

func TestRepairUsesFailingCasesOnly(t *testing.T) {
	out := `{"rule_body_yaml":"rule:\n  kind: go_statement\n","rationale":"改了 kind"}`
	sc := llm.NewScripted().Add("repair", out)
	ag := &fakeAstGrep{tree: "TREE-OF-VALID\n"}
	d := &stages.Deps{LLM: sc, Lang: golang.New(), AstGrep: ag}
	s := newSession(t, "rule:\n  kind: defer_statement\n")
	s.Cases[1].Code = "package p\n\nfunc ok() {}\n"
	s.Attempts = []stages.Attempt{{
		RuleBody: s.RuleBody,
		Failures: []stages.Failure{{Case: "user-valid-1", Kind: stages.Noisy, Hits: 2}},
	}}
	casesBefore := len(s.Cases)

	if err := stages.Repair(context.Background(), d, s); err != nil {
		t.Fatal(err)
	}
	if s.RuleBody != "rule:\n  kind: go_statement\n" || len(s.Cases) != casesBefore {
		t.Fatalf("body = %q, cases = %d", s.RuleBody, len(s.Cases))
	}
	prompt := sc.Requests[0].Messages[0].Content
	wants := []string{
		"MUST NOT report this code but reported it 2 time(s)", "func ok() {}", "TREE-OF-VALID",
	}
	for _, want := range wants {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt 缺少 %q：\n%s", want, prompt)
		}
	}
	if len(ag.dumped) != 1 {
		t.Fatalf("应当只为失败用例导出语法树，实际 %d 次", len(ag.dumped))
	}
}

func TestRepairIncludesProblems(t *testing.T) {
	out := `{"rule_body_yaml":"rule:\n  kind: defer_statement\n","rationale":"r"}`
	sc := llm.NewScripted().Add("repair", out)
	d := &stages.Deps{LLM: sc, Lang: golang.New(), AstGrep: &fakeAstGrep{}}
	s := newSession(t, "fix: x\n")
	s.Attempts = []stages.Attempt{{RuleBody: s.RuleBody, Problems: []string{"v0.1 不允许使用 fix"}}}
	if err := stages.Repair(context.Background(), d, s); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sc.Requests[0].Messages[0].Content, "v0.1 不允许使用 fix") {
		t.Fatal("prompt 缺少拒绝原因")
	}
}

func TestRepairRequiresFailedAttempt(t *testing.T) {
	d := &stages.Deps{LLM: llm.NewScripted(), Lang: golang.New(), AstGrep: &fakeAstGrep{}}
	s := newSession(t, "rule:\n  kind: x\n")
	if err := stages.Repair(context.Background(), d, s); err == nil {
		t.Fatal("没有失败记录时应当报错")
	}
	s.Attempts = []stages.Attempt{{RuleBody: s.RuleBody}}
	if err := stages.Repair(context.Background(), d, s); err == nil {
		t.Fatal("最近一次已通过时应当报错")
	}
}
```

- [ ] **Step 5: 修改 `internal/stages/schemas_test.go`，把新 schema 加进检查**

```go
package stages

import (
	"encoding/json"
	"testing"
)

func TestSchemasAreValidJSON(t *testing.T) {
	schemas := map[string]string{
		"triage":     triageSchema,
		"synthesize": synthesizeSchema,
		"repair":     repairSchema,
	}
	for name, s := range schemas {
		if !json.Valid([]byte(s)) {
			t.Errorf("%s schema 不是合法 JSON", name)
		}
	}
}
```

- [ ] **Step 6: 运行测试，确认失败**

Run: `go test ./internal/stages/`
Expected: 编译失败，`undefined: stages.Synthesize`、`undefined: synthesizeSchema`

- [ ] **Step 7: 在 `internal/stages/schemas.go` 末尾追加**

```go
const synthesizeSchema = `{
  "type": "object",
  "additionalProperties": false,
  "required": ["rule_body_yaml", "rationale", "extra_cases"],
  "properties": {
    "rule_body_yaml": {"type": "string"},
    "rationale": {"type": "string"},
    "extra_cases": {
      "type": "array",
      "items": {
        "type": "object",
        "additionalProperties": false,
        "required": ["expect", "code"],
        "properties": {
          "expect": {"type": "string", "enum": ["invalid", "valid"]},
          "code": {"type": "string"}
        }
      }
    }
  }
}`

const repairSchema = `{
  "type": "object",
  "additionalProperties": false,
  "required": ["rule_body_yaml", "rationale"],
  "properties": {
    "rule_body_yaml": {"type": "string"},
    "rationale": {"type": "string"}
  }
}`
```

- [ ] **Step 8: 写 `internal/stages/synthesize.go`**

```go
package stages

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/prompts"
)

const maxExtraCases = 8

type caseView struct {
	Name    string
	Invalid bool
	Code    string
	AST     string
	Hits    int
}

func viewOf(c *Case) caseView {
	return caseView{Name: c.Name, Invalid: c.Expect == ExpectInvalid, Code: c.Code, AST: c.AST}
}

type extraCase struct {
	Expect Expect `json:"expect"`
	Code   string `json:"code"`
}

type synthesizeOutput struct {
	RuleBodyYAML string      `json:"rule_body_yaml"`
	Rationale    string      `json:"rationale"`
	ExtraCases   []extraCase `json:"extra_cases"`
}

// Synthesize 生成第一版规则主体，并把模型补充的用例补全后加入用例集。
func Synthesize(ctx context.Context, d *Deps, s *Session) error {
	var views []caseView
	for _, c := range s.Cases {
		if c.Origin == OriginUser {
			views = append(views, viewOf(c))
		}
	}
	prompt, err := prompts.Render("synthesize.tmpl", map[string]any{
		"Lang": d.Lang.ID(), "Spec": s.Spec, "Triage": s.Triage,
		"Hints": d.Lang.PromptHints(), "Cases": views,
	})
	if err != nil {
		return err
	}
	req := llm.Request{
		Stage:      "synthesize",
		System:     systemPrompt,
		Messages:   []llm.Message{{Role: "user", Content: prompt}},
		SchemaName: "synthesize",
		Schema:     json.RawMessage(synthesizeSchema),
	}
	var out synthesizeOutput
	validate := func() error {
		if strings.TrimSpace(out.RuleBodyYAML) == "" {
			return errors.New("rule_body_yaml 不能为空")
		}
		for i, c := range out.ExtraCases {
			if c.Expect != ExpectInvalid && c.Expect != ExpectValid {
				return fmt.Errorf("extra_cases[%d].expect %q 不合法", i, c.Expect)
			}
		}
		return nil
	}
	if err := callJSON(ctx, d.LLM, req, &out, validate); err != nil {
		return err
	}
	s.RuleBody, s.Rationale = out.RuleBodyYAML, out.Rationale
	for i, ec := range out.ExtraCases {
		if i >= maxExtraCases {
			msg := fmt.Sprintf("模型补充了 %d 条用例，只保留前 %d 条", len(out.ExtraCases), maxExtraCases)
			s.Warnings = append(s.Warnings, msg)
			break
		}
		code, err := d.Lang.Normalize(ec.Code)
		if err != nil {
			s.Warnings = append(s.Warnings, fmt.Sprintf("丢弃模型补充的第 %d 条用例：%v", i+1, err))
			continue
		}
		s.AddCase(OriginModel, ec.Expect, code)
	}
	return nil
}
```

- [ ] **Step 9: 写 `internal/stages/repair.go`**

```go
package stages

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/prompts"
)

type repairOutput struct {
	RuleBodyYAML string `json:"rule_body_yaml"`
	Rationale    string `json:"rationale"`
}

// Repair 根据最近一次失败的校验结果修改规则主体。用例集保持不变。
func Repair(ctx context.Context, d *Deps, s *Session) error {
	a := s.LastAttempt()
	if a == nil || a.Passed() {
		return errors.New("Repair 需要一次失败的校验结果")
	}
	var failing []caseView
	for _, f := range a.Failures {
		c := s.Case(f.Case)
		if err := ensureAST(ctx, d, c); err != nil {
			return err
		}
		v := viewOf(c)
		v.Hits = f.Hits
		failing = append(failing, v)
	}
	prompt, err := prompts.Render("repair.tmpl", map[string]any{
		"Lang": d.Lang.ID(), "Spec": s.Spec, "Hints": d.Lang.PromptHints(),
		"RuleBody": strings.TrimRight(a.RuleBody, "\n"), "Problems": a.Problems, "Failing": failing,
	})
	if err != nil {
		return err
	}
	req := llm.Request{
		Stage:      "repair",
		System:     systemPrompt,
		Messages:   []llm.Message{{Role: "user", Content: prompt}},
		SchemaName: "repair",
		Schema:     json.RawMessage(repairSchema),
	}
	var out repairOutput
	validate := func() error {
		if strings.TrimSpace(out.RuleBodyYAML) == "" {
			return errors.New("rule_body_yaml 不能为空")
		}
		return nil
	}
	if err := callJSON(ctx, d.LLM, req, &out, validate); err != nil {
		return err
	}
	s.RuleBody, s.Rationale = out.RuleBodyYAML, out.Rationale
	return nil
}
```

- [ ] **Step 10: 运行测试，确认通过**

Run: `go test ./internal/stages/ ./prompts/`
Expected: 全部 `ok`

- [ ] **Step 11: Commit**

```bash
git add prompts internal/stages
git commit -m "feat(stages): add synthesize and repair stages"
```

---

### Task 10: 运行记录

**Files:**
- Create: `internal/runlog/runlog.go`
- Test: `internal/runlog/runlog_test.go`

**Interfaces:**
- Produces: `runlog.Create(root string, now time.Time) (*Log, error)`、`(*Log).Dir() string`、`(*Log).Record(kind string, v any) error`。`*Log` 为 nil 时 `Dir` 返回空串、`Record` 什么都不做。

- [ ] **Step 1: 写失败的测试 `internal/runlog/runlog_test.go`**

```go
package runlog_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/victorljii/vicruleforge/internal/runlog"
)

var now = time.Date(2026, 12, 7, 12, 15, 0, 0, time.UTC)

func TestCreateMakesUniqueDirs(t *testing.T) {
	root := t.TempDir()
	a, err := runlog.Create(root, now)
	if err != nil {
		t.Fatal(err)
	}
	b, err := runlog.Create(root, now)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, ".vicruleforge", "runs", "20261207-121500")
	if a.Dir() != want || b.Dir() != want+"-2" {
		t.Fatalf("a = %s, b = %s", a.Dir(), b.Dir())
	}
}

func TestRecordWritesNumberedJSON(t *testing.T) {
	l, err := runlog.Create(t.TempDir(), now)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Record("input", map[string]string{"spec": "x"}); err != nil {
		t.Fatal(err)
	}
	if err := l.Record("triage", []int{1}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(l.Dir(), "001-input.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal(data, &got); err != nil || got["spec"] != "x" {
		t.Fatalf("got %s, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(l.Dir(), "002-triage.json")); err != nil {
		t.Fatal(err)
	}
}

func TestNilLogIsNoop(t *testing.T) {
	var l *runlog.Log
	if l.Dir() != "" || l.Record("x", 1) != nil {
		t.Fatal("nil Log 应当什么都不做")
	}
}
```

- [ ] **Step 2: 运行测试，确认失败**

Run: `go test ./internal/runlog/`
Expected: 编译失败，`undefined: runlog.Create`

- [ ] **Step 3: 写 `internal/runlog/runlog.go`**

```go
// Package runlog 把一次运行的完整记录写到磁盘，供排查和构建评测集使用。
package runlog

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Log struct {
	dir string
	mu  sync.Mutex
	seq int
}

// Create 在 root/.vicruleforge/runs/ 下新建以时间命名的目录；重名时追加 -2、-3。
func Create(root string, now time.Time) (*Log, error) {
	base := filepath.Join(root, ".vicruleforge", "runs")
	if err := os.MkdirAll(base, 0o755); err != nil {
		return nil, fmt.Errorf("创建运行记录目录失败：%w", err)
	}
	name := now.Format("20060102-150405")
	for i := 1; ; i++ {
		dir := filepath.Join(base, name)
		if i > 1 {
			dir += fmt.Sprintf("-%d", i)
		}
		err := os.Mkdir(dir, 0o755)
		if err == nil {
			return &Log{dir: dir}, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, fmt.Errorf("创建运行记录目录失败：%w", err)
		}
	}
}

func (l *Log) Dir() string {
	if l == nil {
		return ""
	}
	return l.dir
}

// Record 把 v 以 JSON 写成 <序号>-<kind>.json。
func (l *Log) Record(kind string, v any) error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	l.seq++
	n := l.seq
	l.mu.Unlock()
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(l.dir, fmt.Sprintf("%03d-%s.json", n, kind)), data, 0o644)
}
```

- [ ] **Step 4: 运行测试，确认通过**

Run: `go test ./internal/runlog/`
Expected: `ok`

- [ ] **Step 5: Commit**

```bash
git add internal/runlog
git commit -m "feat(runlog): record each run under .vicruleforge/runs"
```

---

### Task 11: 流水线编排

**Files:**
- Create: `internal/pipeline/pipeline.go`
- Test: `internal/pipeline/pipeline_test.go`

**Interfaces:**
- Consumes: `stages.Prepare`、`Triage`、`Inspect`、`Synthesize`、`Verify`、`Repair`、`Session`、`Deps`、`Overrides`、`TriageResult`、`Attempt`、`UnexpressibleError`（Task 5、8、9）、`rule.MarshalTests`、`rule.TestFile`（Task 4）、`runlog.Log`（Task 10）
- Produces:
  - `type Input struct { Spec string; Bad, Good []string; Overrides stages.Overrides; MaxRepair int }`
  - `type Result struct { RuleID, RuleYAML, TestsYAML string; Triage stages.TriageResult; Repairs int; Warnings []string }`
  - `type RepairExhaustedError struct { Rounds int; Last stages.Attempt }`
  - `type Pipeline struct { Deps *stages.Deps; Log *runlog.Log; Progress io.Writer }`、`(*Pipeline).Run(ctx, in Input) (*Result, error)`

- [ ] **Step 1: 写失败的测试 `internal/pipeline/pipeline_test.go`**

用预设的模型响应和真实的 `ast-grep` 跑完整流水线：第一版规则用了 `stopBy: end`，会误报匿名函数里的 `defer`；修复后的规则改成在 `func_literal` 处停下。

```go
package pipeline_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/astgrep/astgreptest"
	"github.com/victorljii/vicruleforge/internal/lang/golang"
	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/internal/pipeline"
	"github.com/victorljii/vicruleforge/internal/stages"
)

const (
	triageOut = `{"verdict":"expressible","reason":"defer 和 for 都是语法结构","limitations":[],` +
		`"rule_id":"no-defer-in-loop","severity":"warning","message":"不要在 for 循环里直接 defer"}`
	tooBroad = `{"rule_body_yaml":"rule:\n  kind: defer_statement\n  inside:\n    kind: for_statement\n` +
		`    stopBy: end\n","rationale":"r","extra_cases":[]}`
	fixed = `{"rule_body_yaml":"rule:\n  kind: defer_statement\n  inside:\n    kind: for_statement\n` +
		`    stopBy:\n      kind: func_literal\n","rationale":"在匿名函数处停下"}`
	badExample  = "for _, p := range paths {\n\tf, _ := os.Open(p)\n\tdefer f.Close()\n}"
	goodExample = "for _, p := range paths {\n\tfunc() {\n\t\tf, _ := os.Open(p)\n\t\tdefer f.Close()\n\t}()\n}"
)

func newPipeline(t *testing.T, sc *llm.Scripted, progress *bytes.Buffer) *pipeline.Pipeline {
	t.Helper()
	d := &stages.Deps{LLM: sc, AstGrep: astgreptest.Runner(t), Lang: golang.New()}
	return &pipeline.Pipeline{Deps: d, Progress: progress}
}

func input(maxRepair int) pipeline.Input {
	return pipeline.Input{
		Spec: "for 循环体里禁止直接 defer", Bad: []string{badExample}, Good: []string{goodExample},
		MaxRepair: maxRepair,
	}
}

func TestRunRepairsUntilPass(t *testing.T) {
	sc := llm.NewScripted().Add("triage", triageOut).Add("synthesize", tooBroad).Add("repair", fixed)
	var progress bytes.Buffer
	res, err := newPipeline(t, sc, &progress).Run(context.Background(), input(3))
	if err != nil {
		t.Fatalf("%v\n进度：\n%s", err, progress.String())
	}
	if res.RuleID != "no-defer-in-loop" || res.Repairs != 1 {
		t.Fatalf("res = %+v", res)
	}
	if !strings.Contains(res.RuleYAML, "func_literal") || !strings.Contains(res.TestsYAML, "invalid:") {
		t.Fatalf("rule:\n%s\ntests:\n%s", res.RuleYAML, res.TestsYAML)
	}
	for _, want := range []string{"能表达", "误报 1 条", "第 1 轮修复", "校验通过"} {
		if !strings.Contains(progress.String(), want) {
			t.Errorf("进度缺少 %q：\n%s", want, progress.String())
		}
	}
}

func TestRunStopsWhenRepairsExhausted(t *testing.T) {
	sc := llm.NewScripted().Add("triage", triageOut).Add("synthesize", tooBroad)
	_, err := newPipeline(t, sc, &bytes.Buffer{}).Run(context.Background(), input(0))
	var re *pipeline.RepairExhaustedError
	if !errors.As(err, &re) || re.Rounds != 0 || len(re.Last.Failures) != 1 {
		t.Fatalf("err = %v", err)
	}
}

func TestRunStopsWhenUnexpressible(t *testing.T) {
	out := `{"verdict":"unexpressible","reason":"需要类型信息","limitations":[],` +
		`"rule_id":"x","severity":"warning","message":"m"}`
	sc := llm.NewScripted().Add("triage", out)
	_, err := newPipeline(t, sc, &bytes.Buffer{}).Run(context.Background(), input(3))
	var ue *stages.UnexpressibleError
	if !errors.As(err, &ue) {
		t.Fatalf("err = %v", err)
	}
}
```

- [ ] **Step 2: 运行测试，确认失败**

Run: `go test ./internal/pipeline/`
Expected: 编译失败，`undefined: pipeline.Pipeline`

- [ ] **Step 3: 写 `internal/pipeline/pipeline.go`**

```go
// Package pipeline 按固定顺序编排各阶段，打印进度并写运行记录。
package pipeline

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/victorljii/vicruleforge/internal/rule"
	"github.com/victorljii/vicruleforge/internal/runlog"
	"github.com/victorljii/vicruleforge/internal/stages"
)

type Input struct {
	Spec      string
	Bad       []string
	Good      []string
	Overrides stages.Overrides
	MaxRepair int
}

type Result struct {
	RuleID    string
	RuleYAML  string
	TestsYAML string
	Triage    stages.TriageResult
	Repairs   int
	Warnings  []string
}

type RepairExhaustedError struct {
	Rounds int
	Last   stages.Attempt
}

func (e *RepairExhaustedError) Error() string {
	return fmt.Sprintf("修复 %d 轮后规则仍未通过测试：%s", e.Rounds, summarize(&e.Last))
}

type Pipeline struct {
	Deps     *stages.Deps
	Log      *runlog.Log
	Progress io.Writer
}

func (p *Pipeline) Run(ctx context.Context, in Input) (*Result, error) {
	// 用例目录放在系统临时目录：放进仓库里可能被 .gitignore 规则挡住，ast-grep 会跳过。
	work, err := os.MkdirTemp("", "vicruleforge-work-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(work)
	s := &stages.Session{Spec: in.Spec, WorkDir: work}
	p.record("input", in)

	if err := stages.Prepare(p.Deps, s, in.Bad, in.Good); err != nil {
		return nil, err
	}
	p.say("分诊中…")
	err = stages.Triage(ctx, p.Deps, s, in.Overrides)
	p.record("triage", s.Triage)
	if err != nil {
		return nil, err
	}
	p.say("分诊结论：%s。%s", verdictLabel[s.Triage.Verdict], s.Triage.Reason)
	for _, l := range s.Triage.Limitations {
		p.say("  局限：%s", l)
	}
	if err := stages.Inspect(ctx, p.Deps, s); err != nil {
		return nil, err
	}
	p.say("生成规则 %s…", s.Meta.ID)
	if err := stages.Synthesize(ctx, p.Deps, s); err != nil {
		return nil, err
	}
	for round := 0; ; round++ {
		a, err := stages.Verify(ctx, p.Deps, s)
		if err != nil {
			return nil, err
		}
		p.record("attempt", a)
		if a.Passed() {
			p.say("校验通过：%d 条用例全部符合预期", len(s.Cases))
			break
		}
		p.say("校验未通过：%s", summarize(a))
		if round >= in.MaxRepair {
			return nil, &RepairExhaustedError{Rounds: round, Last: *a}
		}
		p.say("第 %d 轮修复…", round+1)
		if err := stages.Repair(ctx, p.Deps, s); err != nil {
			return nil, err
		}
	}

	tests, err := rule.MarshalTests(rule.TestFile{
		ID:      s.Meta.ID,
		Valid:   s.Codes(stages.ExpectValid),
		Invalid: s.Codes(stages.ExpectInvalid),
	})
	if err != nil {
		return nil, err
	}
	res := &Result{
		RuleID:    s.Meta.ID,
		RuleYAML:  s.LastAttempt().RuleYAML,
		TestsYAML: tests,
		Triage:    s.Triage,
		Repairs:   len(s.Attempts) - 1,
		Warnings:  s.Warnings,
	}
	p.record("result", res)
	return res, nil
}

var verdictLabel = map[string]string{
	"expressible":   "能表达",
	"partial":       "部分能表达",
	"unexpressible": "不能表达",
}

func summarize(a *stages.Attempt) string {
	if len(a.Problems) > 0 {
		return "规则被拒绝：" + strings.Join(a.Problems, "；")
	}
	var missing, noisy int
	for _, f := range a.Failures {
		if f.Kind == stages.Missing {
			missing++
		} else {
			noisy++
		}
	}
	return fmt.Sprintf("漏报 %d 条，误报 %d 条", missing, noisy)
}

func (p *Pipeline) say(format string, args ...any) {
	if p.Progress != nil {
		fmt.Fprintf(p.Progress, format+"\n", args...)
	}
}

func (p *Pipeline) record(kind string, v any) {
	if err := p.Log.Record(kind, v); err != nil {
		p.say("写运行记录失败：%v", err)
	}
}
```

- [ ] **Step 4: 运行测试，确认通过且没有被跳过**

Run: `go test -v ./internal/pipeline/`
Expected: 3 个测试都是 `PASS`，没有 `SKIP`

- [ ] **Step 5: Commit**

```bash
git add internal/pipeline
git commit -m "feat(pipeline): orchestrate triage, synthesize, verify and repair"
```

---

### Task 12: `new` 命令与端到端测试

**Files:**
- Create: `cmd/vicruleforge/new.go`、`cmd/vicruleforge/config.go`
- Modify: `cmd/vicruleforge/main.go`（退出码映射）、`cmd/vicruleforge/root.go`（注册 `new`）
- Test: `cmd/vicruleforge/config_test.go`、`cmd/vicruleforge/new_test.go`

**Interfaces:**
- Consumes: 前面所有任务的导出接口
- Produces: 命令 `vicruleforge new <规范> [--bad 文件]... [--good 文件]... [--id] [--severity] [--max-repair] [--model] [--repo]`；退出码 0 成功、1 一般错误、2 不能表达、3 修复轮数用完。

- [ ] **Step 1: 写失败的测试 `cmd/vicruleforge/config_test.go`**

```go
package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/pipeline"
	"github.com/victorljii/vicruleforge/internal/stages"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadLLMConfig(t *testing.T) {
	c, err := loadLLMConfig("", env(map[string]string{
		"OPENAI_API_KEY": "k", "VICRULEFORGE_MODEL": "m-env",
	}))
	if err != nil || c.BaseURL != defaultBaseURL || c.Model != "m-env" || c.APIKey != "k" {
		t.Fatalf("c = %+v, err = %v", c, err)
	}
	c, err = loadLLMConfig("m-flag", env(map[string]string{
		"OPENAI_API_KEY": "k", "OPENAI_BASE_URL": "http://x/v1", "VICRULEFORGE_MODEL": "m-env",
	}))
	if err != nil || c.Model != "m-flag" || c.BaseURL != "http://x/v1" {
		t.Fatalf("参数应当优先于环境变量：%+v", c)
	}
}

func TestLoadLLMConfigErrors(t *testing.T) {
	if _, err := loadLLMConfig("m", env(nil)); err == nil || !strings.Contains(err.Error(), "OPENAI_API_KEY") {
		t.Fatalf("err = %v", err)
	}
	_, err := loadLLMConfig("", env(map[string]string{"OPENAI_API_KEY": "k"}))
	if err == nil || !strings.Contains(err.Error(), "模型") {
		t.Fatalf("err = %v", err)
	}
}

func TestExitCode(t *testing.T) {
	tests := []struct {
		err  error
		want int
	}{
		{&stages.UnexpressibleError{Reason: "r"}, 2},
		{&pipeline.RepairExhaustedError{}, 3},
		{errors.New("x"), 1},
	}
	for _, tt := range tests {
		if got := exitCode(tt.err); got != tt.want {
			t.Errorf("exitCode(%T) = %d, want %d", tt.err, got, tt.want)
		}
	}
}
```

- [ ] **Step 2: 写失败的端到端测试 `cmd/vicruleforge/new_test.go`**

用 `httptest` 假冒模型服务，按请求里的 schema 名返回预设响应；`ast-grep` 用真实的。

```go
package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/victorljii/vicruleforge/internal/astgrep"
	"github.com/victorljii/vicruleforge/internal/astgrep/astgreptest"
)

var cannedByStage = map[string]string{
	"triage": `{"verdict":"expressible","reason":"语法结构","limitations":[],` +
		`"rule_id":"no-defer-in-loop","severity":"warning","message":"不要在 for 循环里直接 defer"}`,
	"synthesize": `{"rule_body_yaml":"rule:\n  kind: defer_statement\n  inside:\n` +
		`    kind: for_statement\n    stopBy:\n      kind: func_literal\n","rationale":"r",` +
		`"extra_cases":[]}`,
}

func fakeModel(t *testing.T) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ResponseFormat struct {
				JSONSchema struct {
					Name string `json:"name"`
				} `json:"json_schema"`
			} `json:"response_format"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		content, ok := cannedByStage[body.ResponseFormat.JSONSchema.Name]
		if !ok {
			t.Errorf("意外的阶段 %q", body.ResponseFormat.JSONSchema.Name)
			http.Error(w, "unknown", http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": content}}},
		})
	}))
}

func TestNewEndToEnd(t *testing.T) {
	ag := astgreptest.Runner(t)
	srv := fakeModel(t)
	defer srv.Close()
	t.Setenv(astgrep.EnvBin, ag.Bin)
	t.Setenv("OPENAI_API_KEY", "k")
	t.Setenv("OPENAI_BASE_URL", srv.URL)
	t.Setenv("VICRULEFORGE_MODEL", "fake")

	repo := t.TempDir()
	bad := filepath.Join(repo, "bad.go")
	src := "package p\n\nfunc f(ps []string) {\n\tfor _, p := range ps {\n\t\tdefer use(p)\n\t}\n}\n"
	if err := os.WriteFile(bad, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errb bytes.Buffer
	code := run([]string{"new", "for 循环里禁止 defer", "--bad", bad, "--repo", repo}, &out, &errb)
	if code != 0 {
		t.Fatalf("退出码 = %d\nstderr:\n%s", code, errb.String())
	}
	wants := []string{
		"# rules/no-defer-in-loop.yml", "func_literal", "# rule-tests/no-defer-in-loop-test.yml",
	}
	for _, want := range wants {
		if !strings.Contains(out.String(), want) {
			t.Errorf("stdout 缺少 %q：\n%s", want, out.String())
		}
	}
	if !strings.Contains(errb.String(), "没有提供合规示例") {
		t.Errorf("stderr 应当提示缺少合规示例：\n%s", errb.String())
	}
	runs, _ := filepath.Glob(filepath.Join(repo, ".vicruleforge", "runs", "*", "*-result.json"))
	if len(runs) != 1 {
		t.Fatalf("运行记录里应当有一个 result 文件，实际 %v", runs)
	}
}

func TestNewRequiresSpec(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"new"}, &out, &errb); code != 1 {
		t.Fatalf("退出码 = %d", code)
	}
}

func TestUnknownCommandExitsWithOne(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"nope"}, &out, &errb); code != 1 {
		t.Fatalf("退出码 = %d", code)
	}
	if !strings.Contains(errb.String(), "错误") {
		t.Fatalf("stderr = %q", errb.String())
	}
}
```

- [ ] **Step 3: 运行测试，确认失败**

Run: `go test ./cmd/vicruleforge/`
Expected: 编译失败，`undefined: loadLLMConfig`、`undefined: defaultBaseURL`

- [ ] **Step 4: 写 `cmd/vicruleforge/config.go`**

```go
package main

import "errors"

const defaultBaseURL = "https://api.openai.com/v1"

type llmConfig struct {
	BaseURL string
	APIKey  string
	Model   string
}

// loadLLMConfig 读取模型配置；--model 参数优先于环境变量 VICRULEFORGE_MODEL。
func loadLLMConfig(modelFlag string, getenv func(string) string) (llmConfig, error) {
	c := llmConfig{BaseURL: getenv("OPENAI_BASE_URL"), APIKey: getenv("OPENAI_API_KEY")}
	c.Model = modelFlag
	if c.BaseURL == "" {
		c.BaseURL = defaultBaseURL
	}
	if c.Model == "" {
		c.Model = getenv("VICRULEFORGE_MODEL")
	}
	if c.APIKey == "" {
		return c, errors.New("未设置环境变量 OPENAI_API_KEY")
	}
	if c.Model == "" {
		return c, errors.New("未指定模型：用 --model 参数或环境变量 VICRULEFORGE_MODEL")
	}
	return c, nil
}
```

- [ ] **Step 5: 写 `cmd/vicruleforge/new.go`**

```go
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/victorljii/vicruleforge/internal/astgrep"
	"github.com/victorljii/vicruleforge/internal/lang"
	"github.com/victorljii/vicruleforge/internal/lang/golang"
	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/internal/pipeline"
	"github.com/victorljii/vicruleforge/internal/runlog"
	"github.com/victorljii/vicruleforge/internal/stages"
)

type newOptions struct {
	bad       []string
	good      []string
	id        string
	severity  string
	model     string
	repo      string
	maxRepair int
}

func newNewCmd(stdout, stderr io.Writer) *cobra.Command {
	var o newOptions
	cmd := &cobra.Command{
		Use:   "new <规范>",
		Short: "根据一条自然语言规范生成 ast-grep 规则",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runNew(cmd.Context(), args[0], o, stdout, stderr)
		},
	}
	f := cmd.Flags()
	f.StringArrayVar(&o.bad, "bad", nil, "违规示例文件，可多次指定")
	f.StringArrayVar(&o.good, "good", nil, "合规示例文件，可多次指定")
	f.StringVar(&o.id, "id", "", "规则 ID，默认由模型给出")
	f.StringVar(&o.severity, "severity", "", "error / warning / info / hint，默认由模型给出")
	f.IntVar(&o.maxRepair, "max-repair", 3, "修复阶段的最大轮数")
	f.StringVar(&o.model, "model", "", "模型名，默认读环境变量 VICRULEFORGE_MODEL")
	f.StringVar(&o.repo, "repo", ".", "目标仓库目录，运行记录写在其下的 .vicruleforge/runs/")
	return cmd
}

type llmRecord struct {
	Request    llm.Request  `json:"request"`
	Response   llm.Response `json:"response"`
	Error      string       `json:"error,omitempty"`
	DurationMS int64        `json:"duration_ms"`
}

func runNew(ctx context.Context, spec string, o newOptions, stdout, stderr io.Writer) error {
	cfg, err := loadLLMConfig(o.model, os.Getenv)
	if err != nil {
		return err
	}
	bad, err := readFiles(o.bad)
	if err != nil {
		return err
	}
	good, err := readFiles(o.good)
	if err != nil {
		return err
	}
	ag, err := astgrep.Find()
	if err != nil {
		return err
	}
	if _, err := ag.CheckVersion(ctx); err != nil {
		return err
	}
	l, err := lang.NewRegistry(golang.New()).Get("go")
	if err != nil {
		return err
	}
	log, err := runlog.Create(o.repo, time.Now())
	if err != nil {
		return err
	}
	ag.OnExec = func(e astgrep.Exec) { _ = log.Record("astgrep", e) }
	client := llm.Observe(llm.NewOpenAI(cfg.BaseURL, cfg.APIKey, cfg.Model),
		func(req llm.Request, resp llm.Response, err error, d time.Duration) {
			r := llmRecord{Request: req, Response: resp, DurationMS: d.Milliseconds()}
			if err != nil {
				r.Error = err.Error()
			}
			_ = log.Record("llm-"+req.Stage, r)
		})

	fmt.Fprintf(stderr, "运行记录：%s\n", log.Dir())
	if len(bad) == 0 {
		fmt.Fprintln(stderr, "警告：没有提供违规示例（--bad），规则只能靠模型生成的用例验证，可信度更低。")
	}
	if len(good) == 0 {
		fmt.Fprintln(stderr, "提示：没有提供合规示例（--good），无法检查规则会不会误报你关心的写法。")
	}
	p := &pipeline.Pipeline{
		Deps:     &stages.Deps{LLM: client, AstGrep: ag, Lang: l},
		Log:      log,
		Progress: stderr,
	}
	res, err := p.Run(ctx, pipeline.Input{
		Spec: spec, Bad: bad, Good: good,
		Overrides: stages.Overrides{RuleID: o.id, Severity: o.severity},
		MaxRepair: o.maxRepair,
	})
	if err != nil {
		return err
	}
	for _, w := range res.Warnings {
		fmt.Fprintln(stderr, "警告：", w)
	}
	fmt.Fprintf(stdout, "# rules/%s.yml\n%s\n", res.RuleID, res.RuleYAML)
	fmt.Fprintf(stdout, "# rule-tests/%s-test.yml\n%s", res.RuleID, res.TestsYAML)
	return nil
}

func readFiles(paths []string) ([]string, error) {
	var out []string
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("读取示例文件失败：%w", err)
		}
		out = append(out, string(b))
	}
	return out, nil
}
```

- [ ] **Step 6: 修改 `cmd/vicruleforge/root.go`，在 `root.SetErr(stderr)` 之后注册子命令**

```go
	root.AddCommand(newNewCmd(stdout, stderr))
```

- [ ] **Step 7: 修改 `cmd/vicruleforge/main.go`，扩展退出码**

把常量块和 `exitCode` 替换为：

```go
const (
	exitOK              = 0
	exitError           = 1
	exitUnexpressible   = 2
	exitRepairExhausted = 3
)
```

```go
func exitCode(err error) int {
	var ue *stages.UnexpressibleError
	var re *pipeline.RepairExhaustedError
	switch {
	case errors.As(err, &ue):
		return exitUnexpressible
	case errors.As(err, &re):
		return exitRepairExhausted
	default:
		return exitError
	}
}
```

并在 import 里加上 `"errors"`、`"github.com/victorljii/vicruleforge/internal/pipeline"`、`"github.com/victorljii/vicruleforge/internal/stages"`。

- [ ] **Step 8: 运行全部测试，确认通过**

Run: `go vet ./... ; go test ./...`
Expected: `go vet` 无输出；所有包 `ok`

- [ ] **Step 9: 用真实模型手动跑一次**

```powershell
$env:OPENAI_API_KEY = "<你的 key>"
$env:OPENAI_BASE_URL = "<兼容服务地址，用 OpenAI 官方可省略>"
$env:VICRULEFORGE_MODEL = "<模型名>"
go run ./cmd/vicruleforge new "for 循环体里禁止直接 defer，应抽成函数" `
  --bad testdata/eval/go/no-defer-in-loop/bad.go --good testdata/eval/go/no-defer-in-loop/good.go
```

Expected: stderr 依次出现分诊结论、生成、校验结果；stdout 打印 `# rules/<id>.yml` 和 `# rule-tests/<id>-test.yml` 两段；退出码 0。`.vicruleforge/runs/` 下有本次的运行记录。如果模型服务不支持 `json_schema`，运行记录里会看到第二次请求退回了 `json_object`。

- [ ] **Step 10: Commit**

```bash
git add cmd
git commit -m "feat(cli): add new command wiring the core pipeline"
```

---

## 完成标准

- `go vet ./...` 和 `go test ./...` 在装有 `ast-grep` 0.51.3 的 Windows 和 Linux 上全部通过，设置 `VICRULEFORGE_REQUIRE_ASTGREP=1` 时没有被跳过的测试。
- 4 条标准规则通过各自的全部示例和隐藏用例。
- Task 12 Step 9 用真实模型至少成功生成一条规则。

## 下一份计划的输入

本计划完成后，用 Task 12 Step 9 的方式对 4 个评测用例各跑一次，记下每个用例的修复轮数、模型给的规则是否能通过隐藏用例。这些数据决定下一份计划里 prompt 调优和 `tools/eval` 的优先级。
