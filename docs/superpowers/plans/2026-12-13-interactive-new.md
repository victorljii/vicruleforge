# 交互式创建规则 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `vicruleforge new <规则名>` 在终端里引导用户完成规范、用例、生成和保存，草稿全局持久化。

**Architecture:** 新增 `home`、`draft`、`caseref`、`ask`、`tui`、`wizard` 六个包；`wizard` 只依赖 `ask.Prompter` 接口和一个生成函数，`tui` 用 Bubble Tea 实现该接口；`cmd/vicruleforge/new.go` 负责在非交互和向导之间分流。流水线不变。

**Tech Stack:** Go 1.25.14、cobra、Bubble Tea v1.3.11、bubbles v0.21.1（textarea）、lipgloss、charmbracelet/x/term。

## Global Constraints

- `go.mod` 的 `go` 指令保持 `1.25.14`；所有 `go` 命令用 `GOTOOLCHAIN=local`，依赖不得要求更高版本（`golang.org/x/sys` 固定 `v0.38.0`）。
- 规则 ID 匹配 `^[a-z0-9][a-z0-9-]*$`（`rule.ValidID`）。
- 数据目录：`VICRULEFORGE_HOME`，否则 `os.UserConfigDir()/vicruleforge`。
- 用户可见文字一律中文；代码注释只写代码表达不了的约束。
- 退出码：0 成功，1 错误，2 不能表达，3 修复用完，4 用户中止。
- 文件大小上限 256 KB；粘贴判定阈值：前一按键 15 ms、后续按键 30 ms。

---

### Task 1: 数据目录与运行记录位置

**Files:**
- Create: `internal/home/home.go`, `internal/home/home_test.go`
- Modify: `internal/runlog/runlog.go`, `internal/runlog/runlog_test.go`

**Interfaces:**
- Produces: `home.EnvHome = "VICRULEFORGE_HOME"`；`home.Dir(getenv func(string) string) (string, error)`；`runlog.Create(root string, now time.Time)` 改为在 `root/` 下直接建时间戳目录（调用方传 `<数据目录>/runs`）。

- [ ] 测试：设置环境变量时返回该值；未设置时以 `vicruleforge` 结尾。
- [ ] 实现并通过；调整 runlog 测试的路径断言。

### Task 2: `@` 引用解析与读取

**Files:**
- Create: `internal/caseref/caseref.go`, `internal/caseref/caseref_test.go`

**Interfaces:**
- Produces: `type Ref struct{ Path string; Start, End int }`；`IsRef(s string) bool`；`Parse(s string) (Ref, error)`；`(Ref) String() string`；`Read(base string, r Ref) (string, error)`；`const MaxBytes = 256 << 10`。

- [ ] 表驱动测试：`@a.go`、`@a.go#3`、`@a.go#3-5`、`@a.go#L3-L5`、`@"my dir/a.go"#2`、反斜杠；错误：空路径、`#0`、`#5-3`、`#x`。
- [ ] `Read` 测试：整文件、行区间、越界、目录、超大、NUL。
- [ ] 实现并通过。

### Task 3: 草稿存储

**Files:**
- Create: `internal/draft/draft.go`, `internal/draft/draft_test.go`

**Interfaces:**
- Produces: `ExpectInvalid/ExpectValid = "invalid"/"valid"`；`type Case struct{Expect, Source, Code string}`；`type Result struct{RuleYAML, TestsYAML string}`；`type Draft struct{ID, Spec, Severity string; Cases []Case; CasesConfirmed bool; Result *Result; UpdatedAt time.Time}`；`(*Draft) Codes(expect string) []string`；`type Store struct{Dir string}`；`Load(id) (*Draft, error)`（不存在返回 `ErrNotFound`，损坏返回 `*CorruptError{Path}`）；`Save(*Draft) error`；`Delete(id) error`；`Exists(id) bool`；`Quarantine(id) (string, error)`；`Path(id) string`。

- [ ] 测试：往返、不存在、损坏后隔离、删除、临时文件不残留。
- [ ] 实现并通过。

### Task 4: 提问接口

**Files:**
- Create: `internal/ask/ask.go`

**Interfaces:**
- Produces: `ErrCanceled`；`type Complete int`（`CompleteNone`、`CompleteGoFiles`、`CompleteDirs`）；`type Text struct{Title, Hint, Default string; Multiline bool; Complete Complete; Validate func(string) error}`；`type Choice struct{Key, Label string}`；`type Prompter interface{ Text(Text) (string, error); Choose(title string, choices []Choice) (string, error) }`。

- [ ] 编译通过（纯类型，无测试）。

### Task 5: 补全与终端输入框

**Files:**
- Create: `internal/tui/complete.go`, `internal/tui/complete_test.go`, `internal/tui/input.go`, `internal/tui/input_test.go`, `internal/tui/choose.go`, `internal/tui/choose_test.go`, `internal/tui/terminal.go`

**Interfaces:**
- Consumes: `ask.*`
- Produces: `type Candidate struct{Name, Insert string; Dir bool}`；`Complete(base, typed string, mode ask.Complete) []Candidate`；`type Terminal struct{In io.Reader; Out io.Writer; Base string}` 实现 `ask.Prompter`；`IsTerminal(f *os.File) bool`。

- [ ] 补全测试：根目录、子目录、过滤、隐藏和 vendor 排除、只列目录模式、带引号。
- [ ] 输入框测试：`@in` 出候选 → Tab 接受；括号粘贴多行后回车并触发提交消息得到原文；逐键粘贴（快速回车）得到多行；慢速回车提交；校验失败保持打开并显示错误；Ctrl+C 取消；单行模式回车直接提交。
- [ ] 选择框测试：上下移动、数字键、回车、取消。
- [ ] 实现并通过。

### Task 6: 向导

**Files:**
- Create: `internal/wizard/wizard.go`, `internal/wizard/cases.go`, `internal/wizard/save.go`, `internal/wizard/wizard_test.go`

**Interfaces:**
- Consumes: `ask.Prompter`、`draft.Store`、`caseref`、`lang.Language`、`pipeline.RepairExhaustedError`、`stages.UnexpressibleError`
- Produces: `var ErrAborted`；`type Seed struct{Spec, Severity string; Bad, Good []draft.Case}`；`type Wizard struct{Ask ask.Prompter; Store draft.Store; Lang lang.Language; Generate func(context.Context, draft.Draft) (*draft.Result, error); Out io.Writer; Cwd string}`；`(*Wizard) Run(ctx, id string, seed Seed) error`。

- [ ] 用假提问（按脚本作答、执行 Validate）和假生成函数写测试：新建全流程写出两个文件并删除草稿；恢复草稿跳过已完成步骤；同名改名；无效引用被拒后重输；不能表达 → 修改规范 → 成功；修复用完退出返回该错误且保留草稿；取消返回 `ErrAborted` 且草稿含已填规范；目标文件已存在时覆盖确认；缓存结果直接进入结果菜单。
- [ ] 实现并通过。

### Task 7: 命令接线、文档

**Files:**
- Modify: `cmd/vicruleforge/new.go`, `cmd/vicruleforge/new_test.go`, `cmd/vicruleforge/config.go`, `cmd/vicruleforge/config_test.go`, `cmd/vicruleforge/main.go`, `README.md`, `Makefile`

**Interfaces:**
- Consumes: 以上全部。
- Produces: `loadLLMConfig(modelFlag string, files []string, getenv)`；`exitAborted = 4`。

- [ ] 改端到端测试为 `new no-defer-in-loop --spec ... --bad ...`，运行记录在 `VICRULEFORGE_HOME/runs`，标题为 `# no-defer-in-loop.yml`。
- [ ] 新增：非终端缺 `--spec` 报错；`--yes` 无 `--spec` 报错；非法规则名报错；`ErrAborted` 映射到 4。
- [ ] 配置测试改为多文件合并优先级。
- [ ] 实现、`go vet ./...`、`go test ./...` 全部通过。
- [ ] 更新 README 用法、配置位置、运行记录位置、退出码；Makefile `run` 目标改为 `ID=`。
