# VicRuleForge 使用手册

[English](./usage.en.md) · **简体中文**

[返回首页](../README.md) · [安装](#安装) · [模型配置](#配置) · [界面语言](#界面语言) · [快速开始](#快速开始) · [生成与验证](#规则如何生成)

[交互向导](#使用) · [规则包](#管理和迭代规则包) · [导出](#导出规则包) · [草稿](#管理草稿) · [命令参考](#非交互运行) · [扫描与 CI](#产物怎么用)

[数据目录](#数据目录) · [运行记录](#运行记录) · [隐私](#数据会发到哪里) · [排障](#常见问题) · [退出码](#退出码) · [限制](#目前还没有的) · [开发](#开发)

## 安装

### 本地编译

想自己管理可执行文件，或先试用再决定是否加入 `PATH`，可以用 **Go 1.25.14 或更高版本**从源码编译。已有源码时，在仓库根目录执行最后一行即可。

```sh
git clone https://github.com/victorljii/vicruleforge.git
cd vicruleforge
go build -o ./bin/ ./cmd/vicruleforge
```

保留 `./bin/` 末尾的斜杠，Go 会按当前平台为可执行文件命名。装有 [GNU Make](https://www.gnu.org/software/make/) 时，可用 `make build` 替代最后一行，或用 `make build BINDIR=dist` 把产物放到 `dist/`。

在仓库根目录验证默认构建，无需配置模型或安装 ast-grep：

- **macOS / Linux**：`./bin/vicruleforge --help`
- **Windows PowerShell**：`.\bin\vicruleforge.exe --help`

运行二进制不需要 Go 或 Make。要在其他项目中使用下文的命令，把 `bin` 目录的绝对路径加入 `PATH`，或将命令中的 `vicruleforge` 换成可执行文件的完整路径。

便携安装通常把配置、规则包、草稿和日志放在可执行文件旁。运行 `vicruleforge info` 确认[数据目录](#数据目录)。升级时只替换可执行文件，别删除整个 `bin/`；如果要把数据放到别处，请设置 `VICRULEFORGE_HOME`。

### 其他安装方式

如果希望 Go 管理安装位置，在仓库根目录执行 `go install ./cmd/vicruleforge`，并将 `GOBIN`（默认是 `GOPATH` 下的 `bin`）加入 `PATH`。

如果 Go 能访问远端模块，可以跳过克隆仓库的步骤，直接安装远端版本：

```sh
go install github.com/victorljii/vicruleforge/cmd/vicruleforge@latest
```

### 安装 ast-grep

生成和验证规则需要 [ast-grep 0.51.3 或更高版本](https://ast-grep.github.io/guide/quick-start.html#installation)。安装后用 `ast-grep --version` 检查版本。

如果 `PATH` 中有多个 ast-grep 版本，可将 `VICRULEFORGE_ASTGREP` 设为原生可执行文件的完整路径。Windows 上请指向 `ast-grep.exe`，不要指向 `.cmd` 或 `.bat`。这个变量只影响 VicRuleForge；手动扫描时仍需使用 `PATH` 中的命令或写出完整路径。

## 配置

`new` 需要 **API 密钥和模型名**，即使传了 `--max-repair 0`。`refine` 默认也会在验证前读取模型配置；若只想在本地验证已有规则，用 `refine <规则名> --max-repair 0`。仅用 ast-grep 扫描不需要模型。

### 在当前终端设置

将模型名替换为服务商提供的实际名称。以下示例通过提示输入密钥，避免把密钥写进命令历史。

PowerShell 7：

```powershell
$env:OPENAI_API_KEY = Read-Host "API key" -MaskInput
$env:VICRULEFORGE_MODEL = "your-model-name"
$env:OPENAI_BASE_URL = "https://api.openai.com/v1"
```

Bash：

```bash
read -rsp "API key: " OPENAI_API_KEY; echo
export OPENAI_API_KEY
export VICRULEFORGE_MODEL="your-model-name"
export OPENAI_BASE_URL="https://api.openai.com/v1"
```

### 配置文件与优先级

运行 `vicruleforge info` 查看全局配置路径。每个字段独立取第一个非空值：

1. 命令行参数 `--model`（仅模型名）。
2. 环境变量 `OPENAI_API_KEY`、`OPENAI_BASE_URL`、`VICRULEFORGE_MODEL`。
3. 当前工作目录的 `.vicruleforge.yaml`。
4. [数据目录](#数据目录)的 `config.yaml`。

两个文件格式相同。以下示例保留环境变量中的密钥；如果改用 `api_key` 字段，不要提交或分享该文件。

```yaml
base_url: https://api.openai.com/v1
model: "your-model-name"
locale: zh-CN
```

### 模型服务兼容性

服务须兼容 OpenAI Chat Completions。`base_url` 默认为 `https://api.openai.com/v1`，客户端自动追加 `/chat/completions`，不要填完整接口地址。使用第三方服务时，请同时检查地址、密钥和模型名是否匹配。

客户端先请求严格的 `json_schema` 结构化输出。仅当 HTTP 400 响应正文提到 `response_format` 或 `json_schema` 时，才改用 `json_object`。单次 HTTP 请求超时为 5 分钟；遇到 429 或 5xx 时，分别等待 1、2、4 秒，最多重试 3 次。模型返回的 JSON 不符合阶段要求时，会反馈错误再请求一次。这些重试不计入规则修复轮数。

## 界面语言

默认界面为英语（`en`），不跟随操作系统。要一直使用简体中文，请在[数据目录](#数据目录)的 `config.yaml` 中添加 `locale: zh-CN`。只切换一次可以使用全局参数：

```powershell
vicruleforge --locale zh-CN --help
vicruleforge new no-db-in-loop --lang java --locale en
vicruleforge draft list --locale zh-CN
```

语言按以下顺序取第一个非空值：`--locale`、环境变量 `VICRULEFORGE_LOCALE`、当前目录 `.vicruleforge.yaml` 的 `locale`、数据目录 `config.yaml` 的 `locale`、英语。`en-US` 匹配 `en`，`zh` 匹配 `zh-CN`。不支持的语言会在标准错误中提示并回退到英语，缺少的译文也回退到英语。

`--locale` 控制帮助、向导、进度、工具诊断及新请求的 AI 解释。`--lang` 仍选择 Go、Java 或 Kotlin。生成的 `rule.yml` 中的 `message` 跟随规范语言：即使使用英文界面，中文规范仍要求模型生成中文违规提示。切换界面不会翻译或改写已有规则包、草稿、代码或日志。

## 快速开始

配置好模型后，在空目录下试写一条 Go 规则：禁止在循环体中直接使用 `defer`，但允许在每轮调用的匿名函数里使用。新建以下三个文件，第三个先不交给模型。

`bad.go`（违规）：

```go
package demo
func bad() { for i := 0; i < 3; i++ { defer println(i) } }
```

`good.go`（合规）：

```go
package demo
func good() { for i := 0; i < 3; i++ { func() { defer println(i) }() } }
```

`check.go`（用另一种循环和函数名检查漏报）：

```go
package demo
func check(xs []int) { for _, x := range xs { defer consume(x) } }
func consume(int) {}
```

用前两个文件生成规则并查看主包。`-o .` 还会把独立副本写入当前目录。若已有同名规则，请换一个未使用的 ID，并同步替换下文的路径和命令。

```sh
vicruleforge new no-defer-in-loop --spec "禁止在 for 循环体内直接 defer，允许在循环中的匿名函数内 defer" --purpose "避免资源累积到函数返回才释放" --bad bad.go --good good.go -o .
vicruleforge show no-defer-in-loop
ast-grep scan -r ./no-defer-in-loop/rule.yml bad.go good.go check.go
```

预期 `bad.go` 和 `check.go` 各命中一处，`good.go` 不命中。若漏掉 `check.go`，把它作为违规用例追加到**主包**。验证通过后，将主包重新导出到当前目录，确认覆盖刚才的副本，再扫描一次：

```sh
vicruleforge refine no-defer-in-loop --bad check.go --yes
vicruleforge export no-defer-in-loop -o .
ast-grep scan -r ./no-defer-in-loop/rule.yml bad.go good.go check.go
```

若真实项目中的合法写法被误报，把它单独保存为 `allowed.go`，改用 `--good allowed.go` 追加。若扫描符合预期，无需迭代。脚本中也可以[在迭代时一并导出](#导出规则包)。

## 规则如何生成

`vicruleforge new <规则名>` 在终端里一步步引导你填写规范、设计目的（可选）和正反例，然后跑一条固定的流水线：

1. **补全示例**：根据目标语言补充必要的包、类或函数，检查语法。完整源文件可以直接使用。
2. **分诊**：模型判断抽象语法树（AST）能否表达规范。`expressible` 表示可以表达；`partial` 表示只能覆盖一部分，工具会显示模型给出的限制并继续生成；只有 `unexpressible` 才会停止本次生成。
3. **生成**：对着真实的语法树写规则主体，并补充正反例。
4. **校验**：每条用例作为一个独立文件参与扫描。违规用例至少命中一次才通过，零命中算漏报；合规用例必须零命中，否则算误报。工具不核对命中行或精确次数。
5. **修复**：把失败用例、语法树和最近三次历史校验摘要反馈给模型。用例在修复期间冻结。若新规则被拒绝，下一次请求会同时保留拒绝原因和最近一次实际扫描的失败用例。

验证通过后保存一个独立规则包：`rule.yml` 是规则，`test.yml` 保存正反例，`spec.md` 记录设计目的、原始规范和后续补充。换机器后要继续迭代，请把整个包[迁移到新机器的主包目录](#迁移已有规则)，不需要带上草稿和日志。

### 怎样写规范和用例

- 规范（`--spec`）必填，和后续补充一起决定检查范围。设计目的（`--purpose`）只向模型解释为什么要检查，不能替代规范或扩大检查范围。
- 描述能从代码结构看出的条件和例外。例如「循环体内直接调用 `repo.save`」比「循环里不得写数据库」更明确。判断接收者的真实类型、追踪数据流或跨文件调用通常需要 AST 之外的信息。
- 一条用例只测一个场景。一个文件里有两处违规，即使规则只命中一处，甚至命中别的代码，该用例也会通过。
- 用相似的正反例明确边界，再换变量名、嵌套层级或语法形式。留一些未参与生成的代码独立扫描，检查命中位置。验证通过只说明现有用例符合判定标准，不代表项目里没有误报或漏报。

## 使用

完成[安装](#安装)和[模型配置](#配置)后，在终端里运行以下任一命令：

```powershell
vicruleforge new no-defer-in-loop
vicruleforge new no-db-in-loop --lang java
vicruleforge new no-println --lang kotlin
```

例如，创建 Java 规则时，规范可写「禁止在普通 for 和增强 for 循环内直接调用 `repo.save`」。违规用例粘贴 `for (User u : users) { repo.save(u); }`，合规用例粘贴 `repo.save(u);`。Kotlin 规则可直接粘贴 `fun greet() { println("hello") }` 或引用 `.kt` 文件。

`<规则名>` 就是规则 ID，必须以小写字母或数字开头，只能包含小写字母、数字和连字符。向导会依次询问：

1. **这条规则要检查什么。** 回车提交，Alt+Enter 或 Ctrl+J 换行。
2. **设计目的，可选。** 留空回车跳过。已传 `--purpose`（包括 `--purpose=`）时不再询问。复核时可以选择「修改设计目的」。
3. **违规用例，至少一条。** 每次输入一条：要么引用文件，要么直接粘贴一段代码，或者输入 `?ai` 让 AI 生成。留空回车进入下一步。
4. **合规用例，可以不给。** 录入方式同上。
5. **生成。** 跑上面的流水线，进度逐行打印。失败时可以修改规范、设计目的或用例后重新生成。
6. **保存。** 选择「保存规则包」，写入数据目录的 `bundles/<规则名>/`；再选择是否额外保存到当前目录或其他目录。也可以在保存前选择「基于当前规则继续改进」。

### 引用源文件

| 输入 | 含义 |
| :--- | :--- |
| `@service/user.go` | 整个文件 |
| `@service/user.go#12` | 第 12 行 |
| `@service/user.go#12-20` | 第 12 到 20 行，也可以写 `#L12-L20` |
| `@"my dir/a.go"#3-5` | 路径带空格时加引号 |

输入 `@` 后会列出子目录和当前语言的源文件（Go：`.go`，Java：`.java`，Kotlin：`.kt` 和 `.kts`）。继续输入可以过滤，上下键选择，Tab 确认。所选行应是完整的代码片段，例如 `@src/UserService.java#12-20`。也可以直接粘贴以 `@Override`、`@Test` 等注解开头的方法。

可以直接粘贴多行代码。支持括号粘贴的终端会把整段内容作为一次输入；不支持的终端（包括 Windows 控制台）里，紧跟在其他按键前后到达的回车会当成换行，不会提前提交。

### 让 AI 生成用例

在用例输入框里输入 `?ai` 回车，或在复核菜单里选「让 AI 生成违规用例」「让 AI 生成合规用例」。AI 会参考规范和已有用例，每批请求 4 条新写法；生成合规用例时，会优先写看起来像违规、其实合规的边界例子。

每条都会展示代码，由你选择保留、修改后保留或丢弃。一批审完可以再要一批，并附一句要求，比如「多来几个嵌套在 if 里的」。保留下来的用例和手写的一样，是生成规则时的标准答案，请逐条核对。

## 管理和迭代规则包

```powershell
vicruleforge info
vicruleforge list
vicruleforge show no-db-in-loop
vicruleforge export no-db-in-loop -o ./other-project
vicruleforge delete no-db-in-loop
```

`info` 显示实际目录、全局配置路径及规则和草稿数量。`list` 和 `show` 查看主规则包，`export` 导出副本。`delete` 默认取消，确认后只删除指定主包，不删除独立副本、草稿和运行记录。脚本可用 `delete <规则名> --yes`。这五个管理命令不依赖模型和 ast-grep。

**`refine` 只接受规则名，不接受目录路径。** 它始终以数据目录下 `bundles/<规则名>/` 中的主包为准。项目副本不会自动同步，手工修改副本也不会改变主包。

以下两种方式任选其一。`-o` 只指定保存主包后的导出位置，不改变迭代来源。

```sh
# 在向导保存主包后，再决定是否导出
vicruleforge refine no-db-in-loop

# 保存主包后，导出到 ./other-project/no-db-in-loop/
vicruleforge refine no-db-in-loop -o ./other-project
```

向导从主包开始或恢复其草稿，不合并命令行传入的 `--purpose`、`--spec`、`--bad` 或 `--good`。

1. 反馈漏报时添加违规用例，反馈误报时添加合规用例。可以整段替换设计目的，或逐条补充规范，不改写原始规范。
2. 选择「验证并改进当前规则」，先用现有规则验证全部新旧用例。有失败才让模型增量修复；已有用例受保护，不会被模型删除。若只改设计目的或补充规范且所有用例通过，保存时只更新 `spec.md`，不会重写规则。
3. 通过后可查看三个文件的差异、继续修改或保存。保存前中断可用同一 `refine` 命令恢复；若源包发生变化，则停止覆盖。每个规则名同时只保留一份草稿。

`new` 和 `refine` 默认最多自动修复 3 轮漏报或误报。规则因 YAML、字段或 ast-grep 校验问题被拒绝时，整次运行另有最多 2 轮规则纠错。`--max-repair 0` 同时禁用两种修复。网络错误不会触发规则纠错。

启用修复且达到相应上限后，交互向导会询问是否补充修复提示。输入提示后用当前候选规则和同一组用例再试 1 轮，留空则返回失败菜单。例如：「检查声明和引用是否绑定到同一个变量，注意方法体和声明之间还有一层 block」。提示会发给模型并写入运行日志，不追加到 `spec.md`。非交互运行不询问。

### 导出规则包

`export` 从已保存的主包导出，不读取草稿，不请求模型，不调用 ast-grep，也不生成运行记录。要备份或迁移规则，选择完整包；要让 ast-grep 直接加载规则和用例，选择[项目导出](#直接导出到-ast-grep-项目)。

#### 导出完整包

```sh
vicruleforge export no-db-in-loop -o ./other-project
```

`-o`（`--output`）指定**父目录**。上例将 `rule.yml`、`test.yml`、`spec.md` 原样写入 `./other-project/no-db-in-loop/`。交互式 `new` 或 `refine` 保存主包后也可以选择是否导出完整包，或提前用 `-o` 指定目录。

目标副本已存在时，向导会单独询问是否覆盖，默认取消。取消后，主包保留已保存的变更，原副本不变。只能覆盖 ID 相同、恰好包含三个约定文件的完整规则包。请先备份副本中的手工修改。脚本中的覆盖授权见[非交互导出](#非交互导出)。

#### 直接导出到 ast-grep 项目

在目标项目根目录执行：

```sh
vicruleforge export no-defer-in-loop --rule-dir rules --test-dir rule-tests
```

- `rule.yml` 写入 `rules/no-defer-in-loop.yml`。
- `test.yml` 写入 `rule-tests/no-defer-in-loop-test.yml`。
- 不导出 `spec.md`，不生成快照，不读取或修改 `sgconfig.yml`。

只有 `export` 支持 `--rule-dir` 和 `--test-dir`。两个参数必须成对使用，不能与 `-o` 混用。目录可用绝对路径或相对于当前工作目录的路径，不存在时自动创建。请分别指定与项目[规则和测试配置](#多条规则与-ci)一致的目录。

**项目模式按路径覆盖，不检查已有文件的顶层 `id`。** 任一目标文件已存在时，终端会列出两个路径并一次询问是否写入，默认取消。确认前请检查两个文件，即使原内容不是有效 YAML，确认后也会被替换。工具不会清空目标目录。若第二个文件写入失败，会尝试恢复第一个文件；主包不受影响。

### 迁移已有规则

旧版散装 YAML 和项目副本不会自动导入。要迁移到一台新机器，先运行 `vicruleforge info`，确认目标没有同名主包或草稿。保留原件，在 `<数据目录>/bundles/<规则名>/` 下只放以下三个普通文件，目录名须与规则 ID 一致，路径不要经过符号链接：

- `rule.yml`：单个 YAML 文档，包含 `id`、`language`、`severity`、`message` 和非空的 `rule`。规则主体还可包含 `constraints`、`utils`，不支持 `fix`、`transform`、`rewriters` 等其他顶层字段。
- `test.yml`：单个 YAML 文档，`id` 与规则相同。`invalid` 和 `valid` 分别是违规、合规代码字符串列表。验证时至少需要一条违规用例。
- `spec.md`：按[下述格式](#specmd-格式)保存的规范。

运行 `vicruleforge list` 确认主包已识别，再用 `vicruleforge refine <规则名> --max-repair 0` 进入本地向导，选择「验证并改进当前规则」。验证通过后可先看差异，再决定是否保存。需要模型修复时，配置模型并去掉 `--max-repair 0`。

### `spec.md` 格式

文件必须以 `## Purpose` 或 `## Specification` 开头。只允许以下二级标题，须按顺序出现，整行精确匹配，不随界面语言变化：

1. `## Purpose`：可选。设计目的去掉首尾空白后为空时，省略整段。
2. `## Specification`：必须且只能出现一次，原始规范正文不能全为空白。
3. `## Additional specification`：有补充时才写，至少包含一条以 `- ` 开头的列表项。每次补充追加一项，多行内容的后续行缩进两个空格。

设计目的、规范和补充内容中都不能有以 `## ` 开头的行。旧版纯文本 `spec.md` 不受支持，不会回退读取或自动迁移。`list` 不会把这类包列为可用主包。

以快速开始中的 `no-defer-in-loop` 为例，用 `refine --spec` 先后补充两条要求后，`bundles/no-defer-in-loop/spec.md` 的完整内容如下：

```markdown
## Purpose

避免资源累积到函数返回才释放

## Specification

禁止在 for 循环体内直接 defer，允许在循环中的匿名函数内 defer

## Additional specification

- 也检查使用 `range` 遍历集合的循环。
- 循环体内的 `if` 分支也在检查范围内。
  例如，`if err == nil { defer f.Close() }` 应报违规。
```

## 管理草稿

向导每完成一步都会保存草稿。中途按 Ctrl+C 退出后，运行 `vicruleforge new <规则名>` 可以继续原稿，沿用原来的语言（旧版草稿按 Go 处理），也可以换名新建或覆盖原稿。

```powershell
vicruleforge draft list
vicruleforge draft delete no-db-in-loop
```

`draft list` 按最近更新时间列出规则名、语言、违规和合规用例数以及继续命令（`new` 或 `refine`），损坏的草稿标记为「已损坏」。`draft delete` 默认询问确认，直接回车或按 Ctrl+C 会保留草稿。脚本中需要加 `--yes` 跳过确认。两个命令都只操作本地草稿，不需要模型配置或 ast-grep，也不会删除已保存的规则包。

例如，误建了同名 Go 草稿时，运行 `vicruleforge new no-db-in-loop --lang java`，选择「覆盖已有草稿，重新开始」并确认。**提交新规范前按 Ctrl+C 仍会保留原稿**；提交后，旧规范、用例和生成结果会被替换。若进入向导时已传入非空 `--spec`，确认覆盖后立即替换。覆盖时按新建处理，未指定 `--lang` 时使用 Go。非交互生成不会改动草稿。

继续已有草稿时，以草稿中的规范、设计目的和用例为准，不会合并命令行传入的新内容。已填写或跳过设计目的时不会再问。保存规则包后会清除本次草稿。主包迭代草稿可用 `vicruleforge refine <规则名>` 恢复。

`draft list` 标记为「旧版外部草稿」的记录来自以前按路径迭代的项目副本，不能在同名主包上恢复。工具会保留它。先备份 `drafts/<规则名>/draft.json` 和项目副本，核对需要保留的改动，再决定是否用 `draft delete <规则名>` 清除冲突，重新向主包追加反馈。

## 非交互运行

### 新建规则

`new` 跳过向导的条件是：**非空 `--spec` 加至少一个 `--bad`，或非空 `--spec` 加 `--yes`**。单独给 `--yes` 会报错。缺少必要输入且没有交互终端时，命令也会报错。

```powershell
vicruleforge new no-defer-in-loop --spec "for 循环体里禁止直接 defer，应抽成函数" `
  --bad bad.go --good good.go
vicruleforge new no-println --lang kotlin --spec "禁止调用 println" `
  --bad Bad.kt --good Good.kt
```

上例用 PowerShell 反引号续行，Bash 请改用反斜杠或写成一行。成功后 `new` 保存主包，并把两份 YAML 的内容连续打印到 stdout。不要把整段输出当成 `rule.yml`；扫描请使用已保存的文件。

| 参数 | 说明 | 默认 |
| :--- | :--- | :--- |
| `--lang` | 目标语言：`go`、`java`、`kotlin` | 新建用 `go`，继续时沿用草稿语言 |
| `--spec` | 规范：这条规则要检查什么 | 无，向导里询问 |
| `--purpose` | 设计目的：为什么需要这条规则 | 非交互时留空，向导里询问 |
| `--bad` | 违规示例文件，可多次指定 | 无，向导里询问 |
| `--good` | 合规示例文件，可多次指定 | 无，向导里询问 |
| `--yes` | 允许只给 `--spec`，不授权覆盖 | 否 |
| `-o, --output` | 额外副本的父目录 | 不额外保存 |
| `--overwrite` | 允许非交互新建时替换同名主包和额外副本 | 否 |
| `--severity` | `error` / `warning` / `info` / `hint` | 模型给出 |
| `--max-repair` | 漏报和误报自动修复轮数上限；0 禁用修复 | 3 |
| `--model` | 指定生成和修复模型 | `VICRULEFORGE_MODEL`，再查配置文件 |

没有违规示例时规则只能靠模型生成的用例验证，可信度会下降；没有合规示例时无法检查会不会误报你关心的写法。

### 迭代规则

```sh
vicruleforge refine no-db-in-loop --bad missed.java --good allowed.java --spec "也检查增强 for" --yes
vicruleforge refine no-db-in-loop --severity error --max-repair 0 --yes
vicruleforge refine no-defer-in-loop --purpose "让每轮循环及时释放资源" --yes
vicruleforge refine no-defer-in-loop --purpose= --yes
```

非交互 `refine` 必须同时提供 `--yes` 和至少一项变更：`--bad`、`--good`、非空 `--spec`、`--purpose`（包括 `--purpose=`）或 `--severity`。有同名草稿时会拒绝执行。语言从主包读取，不支持 `--lang`。

| 参数 | 含义 |
| :--- | :--- |
| `--bad` / `--good` | 追加漏报 / 误报用例文件，可重复指定 |
| `--spec` | 追加一条补充规范，不替换原文 |
| `--purpose` | 整段替换设计目的；省略则保留，`--purpose=` 清空并移除 `## Purpose` 段 |
| `--severity` | 修改严重级别，取值同 `new`；未指定时保留原值 |
| `--yes` | 验证通过后直接更新主包，不向 stdout 打印 YAML |
| `-o, --output` | 保存主包后导出副本的父目录 |
| `--overwrite` | 允许覆盖同名完整副本；必须同时给出 `--yes` 和 `-o` |
| `--max-repair` | 默认 3；设为 0 仅本地验证，禁用模型修复和 AI 建议 |
| `--model` | 指定修复模型，优先级同 `new` |

**本地验证不等于只读。** 上面第二条命令验证成功后仍会写入新的严重级别。`refine <规则名> --max-repair 0 --yes` 没有指定变更，会报错。仅想检查时，去掉 `--yes`，在向导中验证后不保存退出；这会保留草稿。

### 非交互导出

`export` 不接受 `--yes`。要么用 `-o` / `--output` 导出完整包，要么同时指定 `--rule-dir` 和 `--test-dir` 导出项目文件。首次导出无需 `--overwrite`；无交互终端时，若目标已存在且未授权覆盖，命令会报错。

以下示例均显式授权覆盖，请按需选择：

```sh
# 主包已经更新：只替换项目副本，不重复追加用例
vicruleforge export no-db-in-loop -o ./other-project --overwrite

# 还有新用例：先迭代主包，验证通过后再替换项目副本
vicruleforge refine no-db-in-loop --bad missed.java --yes -o ./other-project --overwrite

# 只更新 ast-grep 项目的规则和测试文件
vicruleforge export no-db-in-loop --rule-dir rules --test-dir rule-tests --overwrite
```

第二条命令中，`--yes` 授权更新主包，`--overwrite` 授权替换副本。以上命令都把保存路径写到 stderr，不向 stdout 输出 YAML。

### 文件与输出

- `new` 和 `refine` 的 `--bad`、`--good` 都接收普通文件路径，每个文件作为一条用例。`@路径#行号` 只用于向导。
- 进度和保存路径写入 stderr。`-o <目录>` 会额外写入 `<目录>/<规则名>/`。目标与已保存的包相同时跳过，嵌套在包内则拒绝。
- 额外副本写入失败会报错，已保存的主包不回滚。解决冲突后只需重试 `export`，无需重复生成或追加用例。

### 帮助与终端补全

```sh
vicruleforge --version
vicruleforge help
vicruleforge help refine
vicruleforge export --help
vicruleforge new --help
vicruleforge completion --help
vicruleforge completion powershell --help
```

`-v` 等同于 `--version`，`-h` 等同于 `--help`。将 `powershell` 换成 `bash`、`zsh` 或 `fish` 可查看对应的加载方法。去掉 `--help` 会输出补全脚本；加 `--no-descriptions` 可省略补全说明。

## 产物怎么用

### 扫描单条规则

在数据目录下运行以下命令，把 `./src` 换成目标项目的源码路径。仅扫描时只需要 ast-grep 和 `rule.yml`。

```sh
ast-grep scan -r bundles/no-defer-in-loop/rule.yml ./src
```

### 多条规则与 CI

在项目根目录的 `sgconfig.yml` 中分别配置规则目录和测试目录。若已有配置，直接将对应的 `ruleDirs` 和 `testConfigs[].testDir` 路径传给 `export`，不要把测试文件放入规则目录。

```yaml
ruleDirs:
  - rules
testConfigs:
  - testDir: rule-tests
```

按[项目导出](#直接导出到-ast-grep-项目)的示例写入文件后，从项目根目录运行以下命令。第一条验证正反例，不要求已有快照；第二条检查规则和源码加载情况；第三条适用于任何命中都要阻止合并的 CI 任务。

```sh
ast-grep test -c sgconfig.yml --skip-snapshot-tests
ast-grep scan -c sgconfig.yml --inspect summary ./src
ast-grep scan -c sgconfig.yml --error ./src
```

`--error` 仅在本次扫描中把所有规则视为错误；去掉它则使用规则各自的严重级别。将配置和审核过的规则、测试纳入版本管理，迭代后重新导出。CI 扫描无需模型密钥，退出状态由 ast-grep 决定。

## 数据目录

运行 `vicruleforge info` 确认实际位置。显式设置 `VICRULEFORGE_HOME` 时优先使用该目录。便携安装默认使用可执行文件所在目录（例如本地构建的 `bin/`），不是运行命令时的工作目录。

```text
<数据目录>/
  config.yaml                         可选全局配置
  bundles/<规则名>/
    rule.yml
    test.yml
    spec.md
  drafts/<规则名>/draft.json           未完成的创建或迭代
  runs/<规则名>/<时间戳>-<操作>/        分阶段的 JSON 记录
```

如果安装目录不可写或位于已识别的系统、共享或 Go 安装路径，回退到用户配置目录：

- Windows：`%AppData%\vicruleforge\`
- Linux：`~/.config/vicruleforge/`
- macOS：`~/Library/Application Support/vicruleforge/`

升级时不会自动复制、移动或删除旧数据。便携目录没有 `config.yaml` 时会尝试继续读取旧用户目录的配置。若要继续使用旧草稿和日志，可把 `VICRULEFORGE_HOME` 指向旧目录，例如 PowerShell 中运行 `$env:VICRULEFORGE_HOME = "$env:APPDATA\vicruleforge"`，再用 `info` 确认。此设置同时切换所有数据目录。

备份已完成的规则只需复制整个规则包。若要保留未完成的工作，还需备份 `drafts/` 和对应的源包。清理时用 `delete` 删除主包、`draft delete` 删除草稿；确认不再需要排障且没有任务在写入后，可手动删除 `runs/` 中的旧运行目录。

## 运行记录

每次生成、迭代或请求 AI 建议，分别在 `runs/<规则名>/<时间戳>-new/`、`-refine/` 或 `-suggest/` 下记录阶段输入输出、模型请求与响应、ast-grep 调用等信息。同秒重名追加 `-2`、`-3`，不覆盖已有记录。

生成或迭代失败时，按 stderr 中的路径打开本次目录。文件按调用顺序编号，具体记录取决于执行到的阶段：

1. 先看 `*-error.json`，再看最后一份 `*-attempt.json`，区分规则被拒绝和用例未通过。
2. 用 `*-cases.json` 对照失败用例名，检查实际扫描的代码；`*-astgrep.json` 包含命令参数和诊断。
3. 模型相关问题查看对应的 `*-llm-*.json`；分诊范围看 `*-triage.json`。参数或配置检查失败可能还没有生成日志。

## 数据会发到哪里

分诊、生成规则、修复和 AI 建议用例时，工具会把原始规范和全部补充规范发送给配置的模型服务（`base_url`，默认 OpenAI）。设计目的非空时才单独附上。请求还可能包含规则、示例代码和失败用例。

API key 只用于请求头。运行记录和草稿包含代码，Windows 上继承数据目录的访问权限。请使用个人可写的目录，不要把整个安装目录提交或分享；分享规则包前也应检查 `test.yml` 和 `spec.md`。

在不熟悉的项目中运行前，先检查当前目录的 `.vicruleforge.yaml`，尤其是 `base_url`。项目配置的地址可能与环境变量或全局配置中的密钥组合使用。

## 常见问题

- **找不到 ast-grep 或版本过低**：检查 `ast-grep --version` 和 `VICRULEFORGE_ASTGREP` 指向的实际程序。后者优先于 `PATH`，Windows 需使用原生 `.exe`。
- **配置不生效**：用 `vicruleforge info` 确认目录，再按[配置优先级](#配置文件与优先级)检查环境变量和两个 YAML 文件。`info` 不测试模型连通性。
- **HTTP 400 / 401 / 429**：400 检查模型名、接口路径和[结构化输出支持](#模型服务兼容性)；401 核对密钥和服务地址；429 在自动重试后仍失败时，检查配额或稍后重试。
- **示例语法错误**：检查目标语言及报错中的用例序号，补齐括号和语句；引用行范围时不要截断方法，必要时改用完整文件。
- **修复次数耗尽**：从[运行记录](#运行记录)核对误报、漏报和规则错误。先消除互相矛盾的用例，补充能区分两种写法的最小示例，再重试。
- **同名包、草稿冲突或源包已变化**：先运行 `list`、`show <规则名>` 和 `draft list`。优先恢复原草稿；源包变动时先备份两份内容，再决定是否删除旧草稿并基于最新包重新迭代。不要把 `--yes` 当作强制覆盖。
- **迭代后扫描结果不变**：用 `show <规则名>` 核对主包，再用 `export` 重新导出。检查 `--rule-dir` 和 `--test-dir` 是否指向项目配置中的目录。

## 退出码

以下仅适用于 `vicruleforge`。脚本中可在命令结束后立即读取 PowerShell 的 `$LASTEXITCODE` 或 Bash 的 `$?`。

| 退出码 | 含义 |
| :--- | :--- |
| 0 | 命令成功（生成或迭代时规则已验证并保存） |
| 1 | 参数、配置、环境、读写或其他错误；额外副本失败时原包可能已更新 |
| 2 | 分诊结果为 `unexpressible`，本次生成停止 |
| 3 | 验证仍未通过，包括禁用修复时的验证失败 |
| 4 | 用户中途退出向导；用 `draft list` 查看可恢复的草稿 |

## 目前还没有的

- 在真实仓库上回测，展示命中样本并让你确认或反馈
- 生成 `fix` 自动修复
- 编译 `CLAUDE.md` 等规范文档、从 commit diff 生成规则

## 开发

### 使用 GNU Make

以下快捷命令需要 GNU Make（Windows 上可以用 `choco install make` 或 `scoop install make`）。只想[编译二进制](#本地编译)时不需要 Make。

```sh
make build    # 编译到 bin/
make install  # 先编译到 bin/，再安装到 GOBIN（默认 GOPATH/bin）
make test     # 跑测试
make vet      # 静态检查
make fmt      # 仅列出需要 gofmt 的文件，不修改文件
make clean    # 用 rm -f 清理构建的可执行文件，保留数据
```

`make clean` 需要可用的 `rm`，Windows 上可在 Git Bash 等环境中执行。

`make run` 会先编译，再用本地程序创建规则：

```sh
make run ID=no-defer-in-loop
make run ID=no-db-in-loop TARGET_LANG=java
make run ID=no-defer-in-loop SPEC="for 循环体里禁止直接 defer，应抽成函数" BAD=bad.go GOOD=good.go
```

### 新增界面语言

复制 `internal/i18n/locales/en.yaml` 到同目录，文件名使用规范的 BCP 47 标签（例如 `ja.yaml`）。保留消息键和 `{{.Name}}` 等具名参数，翻译完整句子。数量参数用 `{{.Count}}`，按目标语言提供复数形式并保留 `other`。运行 `go test ./internal/i18n` 检查消息键、参数和模板，再重新编译。程序从内嵌文件自动发现语言，无需改命令或另行分发语言包。

### 运行测试

```powershell
go test ./...
```

需要真实 `ast-grep` 的测试在找不到它时会跳过。CI 里设置 `VICRULEFORGE_REQUIRE_ASTGREP=1`，找不到或版本过低时改为失败。

可参考 [Go 规则的扫描测试](../internal/astgrep/integration_test.go)和[误报修复测试](../internal/pipeline/pipeline_test.go)。后者使用预设的模型响应，不需要在线模型服务。
