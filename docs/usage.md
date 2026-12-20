# VicRuleForge 使用手册

[English](./usage.en.md) · **简体中文**

[返回首页](../README.md) · [安装](#安装) · [模型配置](#配置) · [交互向导](#使用) · [非交互运行](#非交互运行) · [退出码](#退出码) · [开发](#开发)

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

## 界面语言

默认界面为英语（`en`），不跟随操作系统。要一直使用简体中文，请在[数据目录](#数据目录)的 `config.yaml` 中添加 `locale: zh-CN`。只切换一次可以使用全局参数：

```powershell
vicruleforge --locale zh-CN --help
vicruleforge new no-db-in-loop --lang java --locale en
vicruleforge draft list --locale zh-CN
```

语言按以下顺序取第一个非空值：`--locale`、环境变量 `VICRULEFORGE_LOCALE`、当前目录 `.vicruleforge.yaml` 的 `locale`、数据目录 `config.yaml` 的 `locale`、英语。`en-US` 匹配 `en`，`zh` 匹配 `zh-CN`。不支持的语言会在标准错误中提示并回退到英语，缺少的译文也回退到英语。

`--locale` 控制帮助、向导、进度、工具诊断及新请求的 AI 解释。`--lang` 仍选择 Go、Java 或 Kotlin。生成的 `rule.yml` 中的 `message` 跟随规范语言：即使使用英文界面，中文规范仍要求模型生成中文违规提示。切换界面不会翻译或改写已有规则包、草稿、代码或日志。

## 规则如何生成

`vicruleforge new <规则名>` 在终端里一步步引导你填写规范、设计目的（可选）和正反例，然后跑一条固定的流水线：

1. **补全示例**：根据目标语言补充必要的包、类或函数，检查语法。完整源文件可以直接使用。
2. **分诊**：模型判断这条规范能不能用 AST 规则表达。需要类型、数据流或跨文件信息的规范会被拒绝，而不是硬凑一条高误报的规则。
3. **生成**：对着真实的语法树写规则主体，并补充正反例。
4. **校验**：每条用例单独扫描，判定漏报（该命中没命中）和误报（不该命中却命中）。
5. **修复**：把失败用例、语法树和最近三次历史校验摘要反馈给模型。用例在修复期间冻结。若新规则被拒绝，下一次请求会同时保留拒绝原因和最近一次实际扫描的失败用例。

验证通过后保存一个独立规则包：`rule.yml` 是规则，`test.yml` 保存正反例，`spec.md` 记录设计目的、原始规范和后续补充。复制整个目录即可在另一台机器上继续迭代，不需要带上草稿和日志。

- 规范（`--spec`）必填，和后续补充一起决定检查范围。设计目的（`--purpose`）只向模型解释为什么要检查，不能替代规范或扩大检查范围。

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

引用文件的写法：

| 输入 | 含义 |
| :--- | :--- |
| `@service/user.go` | 整个文件 |
| `@service/user.go#12` | 第 12 行 |
| `@service/user.go#12-20` | 第 12 到 20 行，也可以写 `#L12-L20` |
| `@"my dir/a.go"#3-5` | 路径带空格时加引号 |

输入 `@` 后会列出子目录和当前语言的源文件（Go：`.go`，Java：`.java`，Kotlin：`.kt` 和 `.kts`）。继续输入可以过滤，上下键选择，Tab 确认。所选行应是完整的代码片段，例如 `@src/UserService.java#12-20`。也可以直接粘贴以 `@Override`、`@Test` 等注解开头的方法。

不想自己写用例时，在用例输入框里输入 `?ai` 回车，或者在复核菜单里选「让 AI 生成违规用例」「让 AI 生成合规用例」。AI 会参考规范和已有用例，一次生成 4 条没覆盖到的写法；生成合规用例时，会优先写看起来像违规、其实合规的边界例子。每条都会展示代码，由你选择保留、修改后保留或丢弃。一批审完可以再要一批，并附一句要求，比如「多来几个嵌套在 if 里的」。保留下来的用例和手写的一样，是生成规则时的标准答案，所以要认真看：AI 写错的用例会把规则带偏。

可以直接粘贴多行代码。支持括号粘贴的终端会把整段内容作为一次输入；不支持的终端（包括 Windows 控制台）里，紧跟在其他按键前后到达的回车会当成换行，不会提前提交。

### 管理和迭代规则包

```powershell
vicruleforge info
vicruleforge list
vicruleforge show no-db-in-loop
vicruleforge refine no-db-in-loop
vicruleforge refine .\other-project\no-db-in-loop
vicruleforge delete no-db-in-loop
```

`info` 显示实际目录、全局配置路径及规则和草稿数量。`list` 和 `show` 查看主规则包；`delete` 默认取消，确认后只删除指定主包，不删除独立副本、草稿和运行记录。脚本可用 `delete <规则名> --yes`。这些管理命令不依赖模型和 ast-grep。

`refine` 接受规则名或规则包目录。裸规则名指向主包，外部目录请写绝对路径或带 `.\` 的相对路径。**只更新打开的那一份**，主包和额外副本不自动同步。覆盖或删除前，目标必须是只有三个约定文件的完整规则包。

1. 反馈漏报时添加违规用例，反馈误报时添加合规用例。可以整段替换设计目的，或逐条补充规范，不改写原始规范。
2. 选择「验证并改进当前规则」，先用现有规则验证全部新旧用例。有失败才让模型增量修复；已有用例受保护，不会被模型删除。若只改设计目的或补充规范且所有用例通过，保存时只更新 `spec.md`，不会重写规则。
3. 通过后可查看三个文件的差异、继续修改或保存。保存前中断可用同一 `refine` 命令恢复；若源包发生变化，则停止覆盖。每个规则名同时只保留一份草稿。

`new` 和 `refine` 默认最多自动修复 3 轮漏报或误报。规则因 YAML、字段或 ast-grep 校验问题被拒绝时，整次运行另有最多 2 轮规则纠错。`--max-repair 0` 同时禁用两种修复。网络错误不会触发规则纠错。

达到相应上限后，交互向导会询问是否补充修复提示。输入提示后用当前候选规则和同一组用例再试 1 轮，留空则返回失败菜单。例如：「检查声明和引用是否绑定到同一个变量，注意方法体和声明之间还有一层 block」。提示会发给模型并写入运行日志，不追加到 `spec.md`。非交互运行不询问。

非交互示例（`--yes` 表示确认验证通过后更新指定包）：

```powershell
vicruleforge refine no-db-in-loop --bad missed.java --good allowed.java --spec "也检查增强 for" --yes
vicruleforge refine no-db-in-loop --severity error --max-repair 0 --yes
vicruleforge refine no-defer-in-loop --purpose "让每轮循环及时释放资源" --yes
vicruleforge refine no-defer-in-loop --purpose= --yes
```

`refine --max-repair 0` 禁用模型修复和 AI 建议，只在本地验证；失败时原包保持不变。旧版散装 YAML 文件不会自动导入。需要继续迭代时，把规则和配套用例**复制**为同一独立目录中的 `rule.yml`、`test.yml`，补上原始规范 `spec.md`，再运行 `refine <目录>`。

### `spec.md` 格式

文件必须以 `## Purpose` 或 `## Specification` 开头。只允许以下二级标题，须按顺序出现，整行精确匹配，不随界面语言变化：

1. `## Purpose`：可选。设计目的去掉首尾空白后为空时，省略整段。
2. `## Specification`：必须且只能出现一次，原始规范正文不能全为空白。
3. `## Additional specification`：有补充时才写，至少包含一条以 `- ` 开头的列表项。每次补充追加一项，多行内容的后续行缩进两个空格。

设计目的、规范和补充内容中都不能有以 `## ` 开头的行。旧版纯文本 `spec.md` 不受支持，不会回退读取或自动迁移。`list` 不会把这类包列为可用主包。

### 管理草稿

向导每完成一步都会保存草稿。中途按 Ctrl+C 退出后，运行 `vicruleforge new <规则名>` 可以继续原稿，沿用原来的语言（旧版草稿按 Go 处理），也可以换名新建或覆盖原稿。

```powershell
vicruleforge draft list
vicruleforge draft delete no-db-in-loop
```

`draft list` 按最近更新时间列出规则名、语言、违规和合规用例数以及继续命令（`new` 或 `refine`），损坏的草稿标记为「已损坏」。`draft delete` 默认询问确认，直接回车或按 Ctrl+C 会保留草稿。脚本中需要加 `--yes` 跳过确认。两个命令都只操作本地草稿，不需要模型配置或 ast-grep，也不会删除已保存的规则包。

例如，误建了同名 Go 草稿时，运行 `vicruleforge new no-db-in-loop --lang java`，选择「覆盖已有草稿，重新开始」并确认。**提交新规范前按 Ctrl+C 仍会保留原稿**；提交后，旧规范、用例和生成结果会被替换。若进入向导时已传入非空 `--spec`，确认覆盖后立即替换。覆盖时按新建处理，未指定 `--lang` 时使用 Go。非交互生成不会改动草稿。

继续已有草稿时，以草稿中的规范、设计目的和用例为准，不会合并命令行传入的新内容。已填写或跳过设计目的时不会再问。保存规则包后会清除本次草稿。主包迭代草稿可用 `vicruleforge refine <规则名>` 恢复。

### 非交互运行

给出 `--spec` 和至少一个 `--bad`（或者加 `--yes`），就不进入向导，直接保存主规则包，并继续把两个 YAML 文件的内容打印到 stdout。保存路径和进度写到 stderr。

```powershell
vicruleforge new no-defer-in-loop --spec "for 循环体里禁止直接 defer，应抽成函数" `
  --bad bad.go --good good.go
vicruleforge new no-println --lang kotlin --spec "禁止调用 println" `
  --bad Bad.kt --good Good.kt
```

`new` 和 `refine` 都支持 `-o <目录>` / `--output <目录>`，在该目录下额外保存一份 `<规则名>/`。额外保存失败会报错，已经保存的主包不回滚。非交互 `new` 遇到同名包会拒绝覆盖，只有显式指定 `--overwrite` 才允许替换主包和额外副本；`new --yes` 不授权覆盖。缺少信息又不在终端里运行时，命令会报错，不会卡在提问上。

参数：

| 参数 | 说明 | 默认 |
| :--- | :--- | :--- |
| `--lang` | 目标语言：`go`、`java`、`kotlin` | 新建用 `go`，继续时沿用草稿语言 |
| `--spec` | 规范：这条规则要检查什么 | 无，向导里询问 |
| `--purpose` | 设计目的：为什么需要这条规则 | 非交互时留空，向导里询问 |
| `--bad` | 违规示例文件，可多次指定 | 无，向导里询问 |
| `--good` | 合规示例文件，可多次指定 | 无，向导里询问 |
| `--yes` | 不进入向导，没有 `--bad` 也直接生成 | 否 |
| `--severity` | `error` / `warning` / `info` / `hint` | 模型给出 |
| `--max-repair` | 漏报和误报自动修复轮数上限；0 禁用修复 | 3 |
| `--model` | 模型名，优先于环境变量 | 环境变量 `VICRULEFORGE_MODEL` |

没有违规示例时规则只能靠模型生成的用例验证，可信度会下降；没有合规示例时无法检查会不会误报你关心的写法。

### 数据目录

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

### 配置

模型配置按优先级读取，前面的覆盖后面的：

1. 命令行参数 `--model`。
2. 环境变量 `OPENAI_API_KEY`、`OPENAI_BASE_URL`、`VICRULEFORGE_MODEL`。
3. 当前目录下的 `.vicruleforge.yaml`。
4. 数据目录下的 `config.yaml`。

两个配置文件格式相同：

```yaml
base_url: https://api.openai.com/v1
model: "替换为可用的模型名"
locale: zh-CN
```

建议通过环境变量 `OPENAI_API_KEY` 提供密钥。若改用配置文件的 `api_key` 字段，请勿提交该文件。`base_url` 默认为 `https://api.openai.com/v1`，客户端会追加 `/chat/completions`。

## 退出码

| 退出码 | 含义 |
| :--- | :--- |
| 0 | 命令成功（生成或迭代时规则已验证并保存） |
| 1 | 配置错误、环境问题或内部错误 |
| 2 | 分诊判定这条规范不能写成 AST 规则 |
| 3 | 修复轮数用完仍未通过测试 |
| 4 | 在向导里中途退出，草稿已保存 |

## 产物怎么用

VicRuleForge 不管理目标项目的目录和配置。使用规则包里的 `rule.yml` 即可直接扫描，例如在数据目录下运行：

```bash
ast-grep scan -r bundles/no-defer-in-loop/rule.yml ./你的代码目录
```

## 运行记录

每次生成、迭代或请求 AI 建议，分别在 `runs/<规则名>/<时间戳>-new/`、`-refine/` 或 `-suggest/` 下记录阶段输入输出、模型请求与响应、ast-grep 调用等信息。同秒重名追加 `-2`、`-3`，不覆盖已有记录。

## 数据会发到哪里

分诊、生成规则、修复和 AI 建议用例时，工具会把原始规范和全部补充规范发送给配置的模型服务（`base_url`，默认 OpenAI）。设计目的非空时才单独附上。请求还可能包含规则、示例代码和失败用例。

API key 只用于请求头。运行记录和草稿包含代码，Windows 上继承数据目录的访问权限。请使用个人可写的目录，不要把整个安装目录提交或分享；分享规则包前也应检查 `test.yml` 和 `spec.md`。

## 目前还没有的

- 在真实仓库上回测，展示命中样本并让你确认或反馈
- 生成 `fix` 自动修复
- 编译 `CLAUDE.md` 等规范文档、从 commit diff 生成规则

## 开发

### 使用 GNU Make

以下快捷命令需要 GNU Make（Windows 上可以用 `choco install make` 或 `scoop install make`）。只想[编译二进制](#本地编译)时不需要 Make。

```sh
make build    # 编译到 bin/
make test     # 跑测试
make vet      # 静态检查
```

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
