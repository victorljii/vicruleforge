<p align="center">
  <img src="./assets/readme/hero.svg" width="100%" alt="VicRuleForge：把代码约定变成 ast-grep 规则。Go 示例：命中循环里直接写的 defer，放行匿名函数里的 defer。">
</p>

[English](./README.en.md) · **简体中文**

**VicRuleForge** 把一句代码约定和一组正反例变成可执行的 [ast-grep](https://ast-grep.github.io/) 规则。模型负责生成和修正规则，ast-grep 逐条验证样例。**用生成的规则扫描项目时，不需要模型。**

为什么图中只有左边违规？Go 会把 `defer` 注册的调用推迟到所属函数返回。左边的调用会随循环累积，右边的 `x()` 则在每轮匿名函数返回时执行。[查看这组扫描测试](./internal/astgrep/integration_test.go)

这个命令行工具支持 **Go、Java、Kotlin**，每条规则针对一种语言。它检查语法结构，不做类型推断、数据流分析或跨文件调用追踪。

## 安装

用 Go 1.25.14 或更高版本，在本仓库根目录执行：

```sh
go install ./cmd/vicruleforge
```

将 Go 的可执行文件目录（`GOBIN`，默认是 `GOPATH` 下的 `bin`）加入 `PATH`。另需安装 **ast-grep ≥ 0.51.3**：

- **macOS / Linux**：运行 `npm install -g @ast-grep/cli@0.51.3`，或下载[预编译包](https://github.com/ast-grep/ast-grep/releases/tag/0.51.3)。
- **Windows**：从[发布页](https://github.com/ast-grep/ast-grep/releases/tag/0.51.3)下载原生 `ast-grep.exe`，将所在目录加入 `PATH`。VicRuleForge 不接受 npm 的 `.cmd` 包装脚本。

## 生成第一条规则

先用环境变量 `OPENAI_API_KEY` 和 `VICRULEFORGE_MODEL` 设置密钥和模型名。默认使用 OpenAI，其他兼容 Chat Completions 的服务可通过 `OPENAI_BASE_URL` 指定。[查看配置文件示例](./docs/usage.md#配置)

在要扫描的 Go 项目根目录启动中文向导：

```sh
vicruleforge new no-defer-in-loop --locale zh-CN -o .
```

1. **规范**：输入「禁止在 `for` 循环里直接使用 `defer`，但允许在循环内的匿名函数中使用」。
2. **违规用例**：粘贴 `for { defer x() }`，提交后在空行回车。
3. **合规用例**：粘贴 `for { func() { defer x() }() }`，同样以空行结束。
4. 选择「生成规则」，校验通过后选择「保存规则包」。

`-o .` 会在当前目录额外保存一份 `no-defer-in-loop/`。其中 `rule.yml` 用于扫描，`test.yml` 保存正反例，`spec.md` 保留原始约定。现在可以直接扫描当前项目：

```sh
ast-grep scan -r ./no-defer-in-loop/rule.yml .
```

要为其他语言生成规则，在 `new` 命令中加 `--lang java` 或 `--lang kotlin`，无需安装 JDK 或 Kotlin 编译器。`--locale` 只切换界面语言，默认为英语。

## 遇到误报或漏报

打开刚才用于扫描的副本：

```sh
vicruleforge refine ./no-defer-in-loop --locale zh-CN
```

把误报加入**合规用例**，把漏报加入**违规用例**。工具先用原规则重跑新旧用例，仍有失败时才请求模型修正。保存只更新打开的副本，不会同步到主规则包。

## 数据与隐私

生成或改进规则时，规范、代码示例、规则和失败用例可能发给配置的模型服务。草稿和运行记录也可能包含源码。用 `vicruleforge info` 查看数据目录；如果只需分享扫描规则，检查后单独分发 `rule.yml` 即可。

[使用手册](./docs/usage.md) · [引用源码与生成用例](./docs/usage.md#使用) · [恢复草稿](./docs/usage.md#管理草稿) · [非交互运行](./docs/usage.md#非交互运行)
