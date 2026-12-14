# Java 和 Kotlin 规则创建

## 入口与兼容性

`vicruleforge new <id> --lang java` 和 `--lang kotlin` 同时适用于向导和非交互生成。
新建时省略 `--lang` 仍使用 Go。每条规则只对应一种目标语言，未知标识在调用模型前报错并列出可用语言。

草稿继续按 ID 存储，增加 `language`，旧草稿按 Go 处理。继续已有草稿时使用保存的语言；
显式传入其他语言时禁止用新语言继续旧草稿，保留换名新建入口。非交互生成不读取草稿。

## 语言插件

沿用 `lang.Language` 和注册表。Go 保留 `go/parser`。Java 和 Kotlin 共用 ast-grep
解析检查，各自提供源码扩展名、片段补全策略和生成、修复提示。无需 JDK、Kotlin 编译器或 CGO。

- Java：保留编译单元，独立方法补外围类，语句补类和方法。提示区分 `for_statement`、
  `enhanced_for_statement` 和 `method_invocation`。
- Kotlin：保留顶层声明和扩展函数，普通语句补函数；区分 `for_statement` 与
  `forEach` 的 `call_expression` 和尾随 `lambda_literal`。
- 检查空输入和解析错误。ast-grep 可对残缺代码返回带 `ERROR` 的树，不能只看退出码。
  这是语法层面的检查，不保证可编译，也不推断类型或跨函数的调用关系。

## 向导与验证

录入用例和修改 AI 建议时，`@` 按语言列出 `.go`、`.java` 或 `.kt`、`.kts`；
目录补全不受影响。Java/Kotlin 中以 `@` 开头的多行注解代码允许直接粘贴。
测试文件的临时扩展名分别为 `.go`、`.java` 和 `.kt`。
AI 建议、规则生成、验证、修复及最终 YAML 均使用同一种语言。

以真实 ast-grep 和本地模拟模型验证两种新语言的正反例及输出，覆盖语法错误、
向导补全、草稿恢复与冲突，并运行原有 Go 测试。现有 Go 示例和评测集保持不变。
