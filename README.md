![VicRuleForge 的 Go 扫描测试：循环里直接 defer 的调用会累积到外层函数返回；放进每轮立即调用的匿名函数里，x() 每轮都会执行。](./assets/readme/hero.svg)

[English](./README.en.md) · **简体中文**

### VicRuleForge 把一句代码约定和一组正反例变成可执行的 [ast-grep](https://ast-grep.github.io/) 规则。

该工具支持 **Go、Java、Kotlin** 语言的 ast-grep 规则生成。

## 安装

**前置条件**

- **Go ≥ 1.25.14**：用于编译和安装 VicRuleForge。
- **[ast-grep](https://ast-grep.github.io/) ≥ 0.51.3**：将其所在目录加入 `PATH`，或通过环境变量 `VICRULEFORGE_ASTGREP` 指定可执行文件的完整路径。Windows 需使用原生 `ast-grep.exe`。

推荐从源码编译：

```sh
git clone https://github.com/victorljii/vicruleforge.git
cd vicruleforge
go build -o ./bin/ ./cmd/vicruleforge
```

将生成的 `bin` 目录加入 `PATH`，即可在其他项目中运行 `vicruleforge`。也可以在仓库根目录运行 `go install ./cmd/vicruleforge`。[查看安装详情](./docs/usage.md#安装)

## 生成第一条规则

可以使用 YAML 配置模型。运行 `vicruleforge info` 查看全局配置文件路径，创建或编辑 `config.yaml`：

```yaml
api_key: "API 密钥"
model: "模型名"
base_url: https://api.openai.com/v1  # 使用 OpenAI 时可省略
```

也可通过[环境变量](./docs/usage.md#配置)配置。请勿提交含密钥的配置文件。

生成 no-defer-in-loop 规则：

```sh
vicruleforge new no-defer-in-loop -o . --lang go --purpose "避免资源累积到函数返回才释放"
```

规范必填，决定检查什么。设计目的（`--purpose`）可选，只向模型解释为什么要检查。省略该参数时，向导会在规范之后询问设计目的，留空回车即可跳过。

1. 规范
   ```text
       禁止在 for 循环里直接使用 defer，但允许在循环内的匿名函数中使用。
   ```
2. 违规用例
   ```go
       for {
           defer x()
       }
   ```
3. 合规用例
   ```go
       for {
           func() {
               defer x()
           }()
       }
   ```
4. 「生成规则」，校验通过后选择「保存规则包」。

`-o .` 会在当前目录额外保存一份 `no-defer-in-loop/`。其中 `rule.yml` 用于扫描，`test.yml` 保存正反例，`spec.md` 记录设计目的、原始规范和后续补充。旧版纯文本 `spec.md` 不再支持。[查看文件格式](./docs/usage.md#specmd-格式)

现在可以直接使用该规则做扫描：

```sh
ast-grep scan -r ./no-defer-in-loop/rule.yml /path/to/project
```

## 根据误报/漏报改进规则

```sh
vicruleforge refine no-defer-in-loop
```

把误报加入**合规用例**，把漏报加入**违规用例**。`refine` 只按规则名迭代工具维护的主包。保存时可以选择导出到项目目录，已有副本不会自动同步。

在向导中可以修改设计目的或逐条补充规范。非交互运行时，用 `vicruleforge refine no-defer-in-loop --purpose "让每轮循环及时释放资源" --yes` 替换目的，用 `--purpose=` 清空。`--spec` 只追加一条补充规范，不改写原文。

也可以随时从主包导出，无需重新生成。按需选择一种方式：

```sh
# 完整规则包：包含规则、测试和规范
vicruleforge export no-defer-in-loop -o .

# ast-grep 项目：分别写入 rules/no-defer-in-loop.yml 和 rule-tests/no-defer-in-loop-test.yml
vicruleforge export no-defer-in-loop --rule-dir rules --test-dir rule-tests
```

已有目标默认不覆盖。脚本中需显式加 `--overwrite`，项目模式按路径替换文件，不检查已有文件的 ID。[查看导出说明](./docs/usage.md#导出规则包)

## 贡献者指南

欢迎一起改进 VicRuleForge！

- **反馈问题**：附上目标语言、规则描述、脱敏后的最小代码示例，以及预期和实际结果。
- **贡献改进**：欢迎补充测试用例、完善文档和翻译，或修复问题、实现新特性。

---
更多指引，详见[使用手册](./docs/usage.md)。
