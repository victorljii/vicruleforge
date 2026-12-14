# VicRuleForge v0.1 设计稿

- 日期：2026-12-03
- 状态：已确认；第 3.3、3.5、4.2 节已按 `ast-grep 0.51.3` 的实测行为修订（2026-12-07）

## 1. 背景与目标

团队里有大量具体的代码约定，比如"for 循环体里禁止直接 `defer`"。这类约定写成文档后靠人记，写进 `CLAUDE.md` 后靠 AI 记，都不可靠；写成静态检查规则又门槛太高。

VicRuleForge 把一条自然语言写的代码约定，编译成一条**经过测试、在真实仓库回测过**的 [ast-grep](https://ast-grep.github.io/) 规则。LLM 只参与生成规则这一步；产物是普通的 `ast-grep` 规则文件，在 CI 或 pre-commit 里运行时不需要任何模型。

项目定位：个人业余开源项目，实现语言 Go，仓库名和命令名都用 `vicruleforge`。

### 1.1 v0.1 范围

- 入口：一条自然语言规范，加上可选的违规示例和合规示例。
- 目标语言：只支持 Go，但语言相关的逻辑全部放进可插拔的语言插件。
- 扫描后端：只用 `ast-grep`，通过它的 CLI 调用。
- LLM：VicRuleForge 内置调用 OpenAI 兼容 API，一条命令跑完整个闭环。
- 回测：在目标仓库扫描、抽样展示命中，由人确认或用一句话反馈后再迭代。

### 1.2 非目标（v0.1 不做）

- 编译 `CLAUDE.md` / `.cursorrules` / `AGENTS.md` 等规范文档，批量生成规则。
- 从修 bug 的 commit diff 生成规则。
- 生成 `fix` 自动修复。
- MCP Server、IDE 插件。
- Go 以外的语言、Semgrep 等其他后端。
- 由 LLM 自动判断回测命中是不是误报。

## 2. 用户体验

### 2.1 命令

```bash
vicruleforge new "for 循环体里禁止直接 defer，应抽成函数" \
  --bad examples/bad.go --good examples/good.go --repo .
```

| 参数 | 说明 | 默认 |
| :--- | :--- | :--- |
| 位置参数 | 自然语言规范 | 必填 |
| `--bad` | 违规示例文件，可多次指定 | 无 |
| `--good` | 合规示例文件，可多次指定 | 无 |
| `--repo` | 回测用的仓库目录，产物也写到这里 | 当前目录 |
| `--id` | 规则 ID | 模型在分诊阶段给出 |
| `--severity` | `error` / `warning` / `info` / `hint` | 模型在分诊阶段给出 |
| `--max-repair` | 修复阶段的最大轮数 | 3 |
| `--model` | 模型名 | 配置文件或环境变量 |
| `--force` | 允许覆盖同 ID 的已有规则 | 关闭 |

`--bad` 和 `--good` 都可以不给，但工具会在不给 `--bad` 时打印警告：没有用户给的违规示例，规则只能靠模型生成的用例验证，可信度更低。

另有一个辅助命令 `vicruleforge doctor`，用来检查 `ast-grep` 是否已安装、版本是否满足最低要求，以及模型配置能否连通。

### 2.2 配置

按以下优先级读取，前面的覆盖后面的：

1. 命令行参数。
2. 仓库根目录的 `.vicruleforge.yaml`（字段：`base_url`、`model`、`api_key`）。这个文件含密钥，必须放进 `.gitignore`。环境变量 `OPENAI_API_KEY` 仍可覆盖文件里的 `api_key`。
3. 环境变量 `OPENAI_API_KEY`、`OPENAI_BASE_URL`、`VICRULEFORGE_MODEL`。

### 2.3 终端交互

运行时依次输出：

1. **分诊结论**：能表达 / 部分能表达（附局限说明）/ 不能表达。
2. **测试结果**：每条用例是否通过，用了几轮修复。
3. **回测报告**：总命中数、涉及文件数，以及带编号的抽样命中。
4. **确认提示**：
   - `[a]` 接受并写入产物；
   - `[r]` 反馈后重新迭代：先输入误报的样本编号（逗号分隔，可留空），再输入一句补充说明（可留空），例如"测试文件不用管"；
   - `[q]` 放弃。

### 2.4 产物

按 `ast-grep` 的标准项目布局写入 `--repo` 目录：

```text
sgconfig.yml                 # 不存在时创建；已存在时只追加缺失的 ruleDirs / testConfigs 条目
rules/<id>.yml
rule-tests/<id>-test.yml
```

写入后，不装 VicRuleForge，直接运行 `ast-grep scan` 和 `ast-grep test` 也能使用和验证这条规则。

## 3. 架构

### 3.1 总体方案

采用**固定流水线 + 有上限的修复循环**：阶段顺序由代码写死，每个需要模型的阶段只调用一次 LLM，并要求输出结构化 JSON；语法树等上下文由程序事先准备好放进 prompt，不让模型自己决定调用什么工具。

这样做，每个阶段都有确定的输入和输出，可以单独测试、录制回放；也不依赖模型的 tool calling 能力，便宜的模型也能跑。

### 3.2 包划分

| 包 | 职责 | 依赖 |
| :--- | :--- | :--- |
| `cmd/vicruleforge` | 命令行入口（cobra）：解析参数、组装依赖、映射退出码 | 其余所有包 |
| `internal/pipeline` | 状态机编排；持有一次运行的 `Session` | `stages`、`report` |
| `internal/stages` | 每个阶段一个文件，签名形如 `func(ctx context.Context, d *Deps, s *Session) error`；`Deps` 持有模型客户端、`ast-grep` 和语言插件 | `llm`、`astgrep`、`lang`、`rule` |
| `internal/llm` | `Client` 接口、OpenAI 兼容实现、录制/回放实现 | 无内部依赖 |
| `internal/astgrep` | 封装 `ast-grep` CLI：导出语法树、跑测试、扫描、检查版本 | 无内部依赖 |
| `internal/rule` | 解析和校验规则 YAML，生成 `ast-grep` 测试文件 | 无内部依赖 |
| `internal/runlog` | 把每次运行的记录写到 `.vicruleforge/runs/` | 无内部依赖 |
| `internal/lang` | 语言插件接口与注册表；v0.1 只有 `golang` 一个实现 | 无内部依赖 |
| `internal/project` | 把产物写成 `ast-grep` 项目布局，合并已有 `sgconfig.yml` | 无内部依赖 |
| `internal/report` | 终端渲染与交互输入 | 无内部依赖 |
| `prompts/` | 各阶段的 prompt 模板，用 `go:embed` 打进二进制 | — |
| `tools/eval` | 评测脚本，仅供开发者使用 | `pipeline` |

### 3.3 语言插件接口

```go
type Language interface {
	// ID 是 ast-grep 的语言标识，例如 "go"。
	ID() string
	// Extensions 是回测时扫描的文件扩展名。
	Extensions() []string
	// Normalize 把代码片段补全成能被完整解析的源码。
	Normalize(snippet string) (string, error)
	// Check 检查补全后的源码有没有语法错误。
	Check(src string) error
	// ExtractCase 从源文件中取出包含 [start, end) 字节区间的最小可解析单元，用作测试用例。
	ExtractCase(src []byte, start, end int) (string, error)
	// PromptHints 返回注入生成阶段 prompt 的语言提示：常用节点类型、写规则的常见坑。
	PromptHints() string
	// BacktestIgnores 返回回测时默认跳过的 glob。
	BacktestIgnores() []string
	// IsGenerated 判断文件是否为生成代码，回测时跳过。
	IsGenerated(src []byte) bool
}
```

Go 插件的实现要点：

- `Normalize`：没有 `package` 子句的片段，补上 `package p`；裸语句再包进 `func _() { ... }`。tree-sitter 的 Go 语法允许裸语句出现在顶层，但那样的语法树里没有函数这一层，"在函数内"一类的规则会对着不真实的结构写；`go/parser` 也要求有 `package` 子句。
- `Check`：用 `go/parser` 解析。`ast-grep` 的 `ast` 格式语法树不显示缺失节点，靠它查不出语法错误。
- `ExtractCase`：用标准库 `go/parser` 找到包含命中区间的顶层声明（通常是一个函数），连同 `package` 子句一起返回。
- `BacktestIgnores`：`vendor/**`、`**/testdata/**`。
- `IsGenerated`：文件头含有 `Code generated` 且以 `DO NOT EDIT.` 结尾的注释行，遵循 Go 官方约定。

新增一门语言需要：实现这个接口，写语言提示，并在 `testdata/eval/<lang>/` 下补评测用例。流水线代码不用改。

### 3.4 LLM 客户端

```go
type Client interface {
	// Complete 发送一次对话请求，Response.Content 是模型输出的 JSON 文本。
	Complete(ctx context.Context, req Request) (Response, error)
}

type Request struct {
	Stage      string // 用于日志和录制回放的键
	System     string
	Messages   []Message
	SchemaName string
	Schema     json.RawMessage // 期望输出的 JSON Schema
}

type Response struct {
	Content string
	Usage   Usage // token 用量，写入运行记录
}
```

- OpenAI 兼容实现优先使用 `response_format: json_schema`；服务端以 400 拒绝该格式时，退回 `json_object` 并把 schema 写进 system prompt。无论哪种方式，各阶段都会把输出严格解码成结构体（不允许未知字段）再逐字段检查；不合格时把错误告诉模型重新请求一次。
- 录制/回放实现按 `Stage` 和请求内容哈希保存响应，供端到端测试使用。

### 3.5 ast-grep 封装

- 导出语法树：运行 `ast-grep run --lang go --debug-query=ast --pattern <补全后的代码> <空目录>`。树打印在 stderr 上，以 `Debug AST:` 开头的下一行起，到空行或 `Error:` 行为止。代码有多个顶层节点时，`ast-grep` 打印完树后会报"不是合法模式"并以退出码 8 结束；只要截到了树，退出码 0、1、8 都视为成功。用 `ast` 格式（只含具名节点）而不是 `cst`，更省 token。
- 逐条判定用例：每条用例写成临时目录下的一个文件，运行 `ast-grep scan --rule <规则文件> --json=stream <目录>`，按 `file` 字段统计每个文件的命中数。`ast-grep test` 只输出给人看的文本，不用它判定。`scan` 的退出码不反映有没有命中（`warning` 级命中时仍是 0），只看 JSON。
- 交付前的一致性检查：写入产物前，在临时项目里运行 `ast-grep test --skip-snapshot-tests`，只看退出码是否为 0，确认交付出去的测试文件本身能通过。
- 回测扫描：`ast-grep scan --rule <规则文件> --json=stream <repo>`。
- JSON 里的 `line`、`column` 从 0 开始，展示时加 1。
- 最低版本为 `0.51.3`，写在 `internal/astgrep/version.go`。上述参数和输出格式都以这个版本的行为为准，由集成测试锁定。

## 4. 流水线

### 4.1 Session

一次运行的全部状态都放在 `Session` 里，各阶段只读写它：

- 输入：规范原文、用户示例（违规 / 合规）、语言、配置。
- 分诊结果：`verdict`、理由、局限说明、ID、级别、提示文案。
- 语法树：每个示例补全后的源码及其语法树（`ast` 格式）。
- 用例集：每条用例标明来源（`user`、`model`、`feedback`）和期望（`invalid` 应命中、`valid` 不应命中）。
- 当前候选规则，以及历次尝试和失败原因。
- 回测结果与抽样。
- 用户反馈历史。

### 4.2 阶段

| # | 阶段 | 类型 | 输入 | 输出 / 行为 |
| :--- | :--- | :--- | :--- | :--- |
| 1 | 分诊 | LLM | 规范、示例 | `verdict`、理由、局限、ID、级别、提示文案。`unexpressible` 时结束，退出码 2 |
| 2 | 导出语法树 | 确定性 | 示例 | 补全后的源码与语法树。用户示例未通过 `Check` 时直接报错退出（退出码 1），因为对着有语法错误的示例写不出可靠的规则 |
| 3 | 生成 | LLM | 规范、分诊结论、语法树、语言提示 | 规则 YAML、模型补充的用例、写法说明。模型补充的用例未通过 `Check` 时丢弃并记录 |
| 4 | 校验 | 确定性 | 候选规则、用例集 | 结构校验 + 逐条用例扫描判定。失败分两类：漏报（`invalid` 没命中）和误报（`valid` 被命中） |
| 5 | 修复 | LLM | 校验失败详情、失败用例及其语法树 | 新的规则 YAML。用例集冻结，只能改规则。超过 `--max-repair` 轮仍失败则结束，退出码 3 |
| 6 | 回测 | 确定性 | 通过校验的规则、`--repo` | 总命中数、文件数、抽样 |
| 7 | 确认 | 人工 | 回测报告 | 接受 → 写入产物；反馈 → 阶段 8；放弃 → 退出码 4 |
| 8 | 迭代 | LLM | 当前规则、带编号的抽样、反馈、新增用例 | 新的规则 YAML，回到阶段 4 |

阶段 2 里补全和语法检查用户示例的部分（`Prepare`）提前到分诊之前执行，示例有语法错误时不必浪费一次模型调用；导出语法树（`Inspect`）仍在分诊之后。

生成和修复阶段的模型只输出规则主体（`rule`，以及可选的 `constraints`、`utils`）；`id`、`language`、`severity`、`message` 由程序根据分诊结果和命令行参数拼进去，避免模型改动这些字段。

### 4.3 关键约束

- **用户示例是权威用例**：规则必须通过所有 `user` 来源的用例。
- **生成阶段可以补用例，修复阶段不能改用例**：防止模型通过修改或删除用例来让测试通过。
- **用户标出的误报由程序转成用例**：用户输入的误报编号，由 `Language.ExtractCase` 取出对应代码，作为 `feedback` 来源的 `valid` 用例加入用例集，不经过模型。之后每一版规则都必须排除这些代码。补充说明原样交给迭代阶段的模型。编号和说明分两次输入，程序不从自然语言里猜编号。
- **规则内容限制**：`language` 必须是 `go`；v0.1 不允许出现 `fix`、`transform`、`rewriters` 字段，出现则视为校验失败。
- **回测抽样**：最多 10 条，按文件轮流抽取，每条附前后 3 行上下文。命中 0 条不算失败，报告里注明"当前仓库没有命中"。
- **迭代上限**：确认 → 迭代的循环最多 5 次，用完后只能接受或放弃。

## 5. 错误处理

| 情况 | 处理 |
| :--- | :--- |
| `ast-grep` 未安装或低于最低版本 | 运行前检查，打印安装方法，退出码 1 |
| 模型返回 429 或 5xx | 指数退避重试，最多 3 次 |
| 模型返回的 JSON 不合法或不符合 schema | 带上解析错误重新请求一次；仍失败则保存运行记录并终止，退出码 1 |
| 规则 YAML 不合法、缺字段、语言错误 | 当作校验失败，进入修复阶段 |
| 产物目录已有同 ID 规则 | 拒绝写入，提示使用 `--force` |
| 用户按 Ctrl+C | 保存运行记录，不写入任何产物 |

退出码汇总：

| 退出码 | 含义 |
| :--- | :--- |
| 0 | 规则已接受并写入 |
| 1 | 配置错误、环境问题或内部错误 |
| 2 | 分诊判定规范不能写成 AST 规则 |
| 3 | 修复轮数用完仍未通过测试 |
| 4 | 用户放弃 |

**不污染目标仓库**：用户接受之前，只写临时目录和 `.vicruleforge/runs/`。产物先写临时文件再重命名。首次运行时提示把 `.vicruleforge/` 加入 `.gitignore`。

**数据外发**：用户示例和回测抽样的代码会发送给配置的模型服务，README 中明确说明。

## 6. 可观测性

每次运行在 `.vicruleforge/runs/<时间戳>/` 下保存：

- 每个阶段的输入、输出和耗时；
- 每次模型调用的完整 prompt、原始响应和 token 用量；
- 每次 `ast-grep` 调用的命令行、退出码、stdout 和 stderr；
- 最终产物或失败原因。

这些记录用来排查问题，也是构建评测集的素材。

## 7. 测试与评测

- **单元测试**：覆盖每个确定性阶段、规则结构校验、用例冻结逻辑、误报编号解析，以及 Go 插件的 `Normalize`、`ExtractCase`、`IsGenerated`。
- **`ast-grep` 集成测试**：在 CI 中对最低支持版本的真实二进制运行，锁定参数和输出格式。
- **端到端测试**：用录制好的模型响应回放整条流水线，不联网，结果确定。
- **评测集**：`testdata/eval/go/<用例名>/`，每个用例包含：
  - `spec.md`：自然语言规范；
  - `bad.go`、`good.go`：交给工具的示例；
  - `holdout/invalid/*.go`、`holdout/valid/*.go`：隐藏用例，从不给模型看，用来衡量规则的泛化能力。

  `tools/eval` 对每个用例跑一遍 `new`（回测和确认阶段自动跳过），统计隐藏用例通过率、平均修复轮数和 token 消耗。v0.1 发布前攒够 15 个 Go 用例。

## 8. 后续路线

以下内容不在 v0.1 范围内，记录在这里，是为了让 v0.1 的接口给它们留好位置：

- 新入口：编译 `CLAUDE.md` 等规范文档、从 commit diff 生成规则。两者都复用 `new` 的流水线，只是在前面加一个把输入拆成"规范 + 示例"的适配层。
- 生成 `fix` 自动修复，并用 `ast-grep test` 的快照测试验证。
- 更多语言插件（TypeScript、Python 等）。
- MCP Server，把各确定性阶段暴露给宿主 Agent。
- 由 LLM 对回测命中做误报预判，减少人工确认的工作量。
