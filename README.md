# VicRuleForge

把一条自然语言写的代码约定，编译成一条**经过测试**的 [ast-grep](https://ast-grep.github.io/) 规则。

模型只参与生成规则这一步。产物是普通的 `ast-grep` 规则文件，在 CI 或 pre-commit 里运行时不需要任何模型。

支持 Go、Java 和 Kotlin。每条规则针对一种语言，默认 Go。

## 它做什么

`vicruleforge new <规则名>` 在终端里一步步引导你写出规范和正反例，然后跑一条固定的流水线：

1. **补全示例**：根据目标语言补充必要的包、类或函数，检查语法。完整源文件可以直接使用。
2. **分诊**：模型判断这条规范能不能用 AST 规则表达。需要类型、数据流或跨文件信息的规范会被拒绝，而不是硬凑一条高误报的规则。
3. **生成**：对着真实的语法树写规则主体，并补充正反例。
4. **校验**：每条用例单独扫描，判定漏报（该命中没命中）和误报（不该命中却命中）。
5. **修复**：校验失败时把具体报错回传给模型改规则，用例冻结，模型不能通过改用例来让测试通过。最多修复 `--max-repair` 轮。

通过后得到两个文件：规则文件和 `ast-grep` 测试文件。

## 安装

需要 Go 1.25 和 `ast-grep` 0.51.3 或更高版本。Java 和 Kotlin 使用 ast-grep 内置的语法解析器，不需要 JDK 或 Kotlin 编译器。语法检查不保证代码可编译，也不解析调用链。

```bash
go install github.com/victorljii/vicruleforge/cmd/vicruleforge@latest
```

`ast-grep` 按平台安装：

- Linux / macOS：`npm install -g @ast-grep/cli@0.51.3`，或从 [发布页](https://github.com/ast-grep/ast-grep/releases/tag/0.51.3) 下载对应平台的压缩包。
- Windows：下载 [发布页](https://github.com/ast-grep/ast-grep/releases/tag/0.51.3) 的 `app-x86_64-pc-windows-msvc.zip`，把 `ast-grep.exe` 的路径设到环境变量 `VICRULEFORGE_ASTGREP`。Windows 上通过 npm 安装得到的是 `.cmd` 包装脚本，会把多行参数搞乱，VicRuleForge 会直接拒绝它。

## 使用

先配置模型（见下面的配置），然后在终端里运行：

```powershell
vicruleforge new no-defer-in-loop
vicruleforge new no-db-in-loop --lang java
vicruleforge new no-println --lang kotlin
```

例如，创建 Java 规则时，规范可写「禁止在普通 for 和增强 for 循环内直接调用 `repo.save`」。违规用例粘贴 `for (User u : users) { repo.save(u); }`，合规用例粘贴 `repo.save(u);`。Kotlin 规则可直接粘贴 `fun greet() { println("hello") }` 或引用 `.kt` 文件。

`<规则名>` 就是规则 ID，只能包含小写字母、数字和连字符。向导会依次询问：

1. **这条规则要检查什么。** 回车提交，Alt+Enter 或 Ctrl+J 换行。
2. **违规用例，至少一条。** 每次输入一条：要么引用文件，要么直接粘贴一段代码，或者输入 `?ai` 让 AI 生成。留空回车进入下一步。
3. **合规用例，可以不给。** 录入方式同上。
4. **生成。** 跑上面的流水线，进度逐行打印。失败时可以修改规范或用例后重新生成。
5. **保存。** 选择目录（留空表示当前目录），写入 `<规则名>.yml` 和 `<规则名>-test.yml`。

引用文件的写法：

| 输入 | 含义 |
| :--- | :--- |
| `@service/user.go` | 整个文件 |
| `@service/user.go#12` | 第 12 行 |
| `@service/user.go#12-20` | 第 12 到 20 行，也可以写 `#L12-L20` |
| `@"my dir/a.go"#3-5` | 路径带空格时加引号 |

输入 `@` 后会列出子目录和当前语言的源文件（Go：`.go`，Java：`.java`，Kotlin：`.kt` 和 `.kts`）。继续输入可以过滤，上下键选择，Tab 确认。所选行应是完整的代码片段，例如 `@src/UserService.java#12-20`。也可以直接粘贴以 `@Override`、`@Test` 等注解开头的方法。

不想自己写用例时，在用例输入框里输入 `?ai` 回车，或者在复核菜单里选「让 AI 生成违规用例」「让 AI 生成合规用例」。AI 会参考规范和已有用例，一次生成 4 条没覆盖到的写法；生成合规用例时，会优先写看起来像违规、其实合规的边界例子。每条都会展示代码，由你选择保留、修改后保留或丢弃。一批审完可以再要一批，并附一句要求，比如「多来几个嵌套在 if 里的」。保留下来的用例和手写的一样，是生成规则时的标准答案，所以要认真看：AI 写错的用例会把规则带偏。

每完成一步，草稿都会保存。中途按 Ctrl+C 退出后，运行 `vicruleforge new <规则名>` 会沿用草稿的语言（旧版草稿按 Go 处理）。如果指定了与草稿不同的 `--lang`，可以换个名字新建，原草稿保留。

可以直接粘贴多行代码。支持括号粘贴的终端会把整段内容作为一次输入；不支持的终端（包括 Windows 控制台）里，紧跟在其他按键前后到达的回车会当成换行，不会提前提交。

### 非交互运行

给出 `--spec` 和至少一个 `--bad`（或者加 `--yes`），就不进入向导，直接生成并把两个文件的内容打印到 stdout，适合脚本和 CI：

```powershell
vicruleforge new no-defer-in-loop --spec "for 循环体里禁止直接 defer，应抽成函数" `
  --bad bad.go --good good.go
vicruleforge new no-println --lang kotlin --spec "禁止调用 println" `
  --bad Bad.kt --good Good.kt
```

缺少信息又不在终端里运行时（比如在管道里），命令会报错说明缺什么，不会卡在提问上。

参数：

| 参数 | 说明 | 默认 |
| :--- | :--- | :--- |
| `--lang` | 目标语言：`go`、`java`、`kotlin` | 新建用 `go`，继续时沿用草稿语言 |
| `--spec` | 规范：这条规则要检查什么 | 无，向导里询问 |
| `--bad` | 违规示例文件，可多次指定 | 无，向导里询问 |
| `--good` | 合规示例文件，可多次指定 | 无，向导里询问 |
| `--yes` | 不进入向导，没有 `--bad` 也直接生成 | 否 |
| `--severity` | `error` / `warning` / `info` / `hint` | 模型给出 |
| `--max-repair` | 修复阶段的最大轮数 | 3 |
| `--model` | 模型名，优先于环境变量 | 环境变量 `VICRULEFORGE_MODEL` |

没有违规示例时规则只能靠模型生成的用例验证，可信度会下降；没有合规示例时无法检查会不会误报你关心的写法。

### 数据目录

草稿、运行记录和全局配置都放在数据目录里，与在哪个目录执行命令无关：

- Windows：`%AppData%\vicruleforge\`
- Linux：`~/.config/vicruleforge/`
- macOS：`~/Library/Application Support/vicruleforge/`

设置环境变量 `VICRULEFORGE_HOME` 可以改到别处。

### 配置

配置按优先级读取，前面的覆盖后面的：

1. 命令行参数 `--model`。
2. 环境变量 `OPENAI_API_KEY`、`OPENAI_BASE_URL`、`VICRULEFORGE_MODEL`。
3. 当前目录下的 `.vicruleforge.yaml`。
4. 数据目录下的 `config.yaml`。

两个配置文件格式相同：

```yaml
base_url: https://example.com/v1
model: gpt-5.4
api_key: sk-...
```

配置文件含密钥，不要提交；`.vicruleforge.yaml` 已经在 `.gitignore` 里。都没有 `base_url` 时默认 `https://api.openai.com/v1`。

## 本地编译

需要 [GNU make](https://www.gnu.org/software/make/)（Windows 上可以用 `choco install make` 或 `scoop install make`）。

```bash
make build    # 编译出 ./bin/vicruleforge（Windows 上是 vicruleforge.exe）
make test     # 跑测试
make vet      # 静态检查
```

编译出来后直接试用：

```bash
make run ID=no-defer-in-loop
make run ID=no-db-in-loop TARGET_LANG=java
make run ID=no-defer-in-loop SPEC="for 循环体里禁止直接 defer，应抽成函数" BAD=bad.go GOOD=good.go
```

退出码：

| 退出码 | 含义 |
| :--- | :--- |
| 0 | 规则通过测试，已保存（向导）或已打印到 stdout（非交互） |
| 1 | 配置错误、环境问题或内部错误 |
| 2 | 分诊判定这条规范不能写成 AST 规则 |
| 3 | 修复轮数用完仍未通过测试 |
| 4 | 在向导里中途退出，草稿已保存 |

## 产物怎么用

VicRuleForge 只负责产出规则，不关心规则用在哪个项目。直接用规则文件扫描：

```bash
ast-grep scan -r no-defer-in-loop.yml ./你的代码目录
```

也可以把两个文件放进项目里，比如：

```text
rules/<id>.yml
rule-tests/<id>-test.yml
```

再在项目根目录的 `sgconfig.yml` 里加上：

```yaml
ruleDirs:
  - rules
testConfigs:
  - testDir: rule-tests
```

之后不装 VicRuleForge 也能用：

```bash
ast-grep test --skip-snapshot-tests
ast-grep scan
```

测试文件里只有正反例，没有诊断快照，所以 `ast-grep test` 要加 `--skip-snapshot-tests`；想锁定报错位置，先运行一次 `ast-grep test --update-all` 生成快照。

## 运行记录

每次生成在数据目录的 `runs/<时间戳>/` 里保存完整记录：各阶段的输入输出、每次模型调用的 prompt 和响应、每次 `ast-grep` 调用的命令和输出。

## 数据会发到哪里

你提供的规范、示例代码，以及模型生成的用例，都会发送给你配置的模型服务（`base_url`，默认 OpenAI）。API key 只用于请求头，模型报错里如果回显了它会被替换掉，不会写进运行记录。运行记录保存在本地，Linux 和 macOS 上只有你自己能读；Windows 上它继承数据目录的访问权限，默认在你的用户目录下。草稿里保存着你录入的代码片段，也放在同一个数据目录里。

## 目前还没有的

- 合并项目的 `sgconfig.yml`
- 在真实仓库上回测，展示命中样本并让你确认或反馈
- 生成 `fix` 自动修复
- 编译 `CLAUDE.md` 等规范文档、从 commit diff 生成规则

## 开发

```powershell
go test ./...
```

需要真实 `ast-grep` 的测试在找不到它时会跳过。CI 里设置 `VICRULEFORGE_REQUIRE_ASTGREP=1`，找不到或版本过低时改为失败。

评测用例在 `testdata/eval/go/`，每个目录有规范、示例、一条手写的标准规则和隐藏用例。
