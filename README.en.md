<p align="center">
  <img src="./assets/readme/hero.en.svg" width="100%" alt="VicRuleForge turns coding conventions into ast-grep rules. This Go rule flags defer directly inside a loop but allows it inside an anonymous function.">
</p>

**English** · [简体中文](./README.md)

**VicRuleForge** is a CLI that turns a coding convention and a few examples into an [ast-grep](https://ast-grep.github.io/) rule. A language model writes and revises the rule, and ast-grep checks it against each example. **You can then scan your project without a model.**

Why flag only the loop on the left? In Go, deferred calls run when the enclosing function returns. On the left, pending calls pile up with each iteration. On the right, the anonymous function returns on every iteration, so `x()` runs each time. [See the scan tests](./internal/astgrep/integration_test.go).

VicRuleForge supports **Go, Java, and Kotlin**, one language per rule. It checks syntax, not types, data flow, or calls across files.

## Install

With Go 1.25.14 or later, run this from the root of this repository:

```sh
go install ./cmd/vicruleforge
```

Add Go's binary directory (`GOBIN`, or `GOPATH/bin` by default) to your `PATH`. You'll also need **ast-grep 0.51.3 or later**:

- **macOS / Linux:** Run `npm install -g @ast-grep/cli@0.51.3` or download a [prebuilt binary](https://github.com/ast-grep/ast-grep/releases/tag/0.51.3).
- **Windows:** Download the native `ast-grep.exe` from the [release page](https://github.com/ast-grep/ast-grep/releases/tag/0.51.3) and add its directory to your `PATH`. VicRuleForge doesn't accept npm's `.cmd` wrapper.

## Create your first rule

Set `OPENAI_API_KEY` to your API key and `VICRULEFORGE_MODEL` to the model name. VicRuleForge uses OpenAI by default. To use another Chat Completions provider, set `OPENAI_BASE_URL` to its API base URL. [Configuration example (in Chinese)](./docs/usage.md#配置).

From the root of the Go project you want to scan, start the wizard:

```sh
vicruleforge new no-defer-in-loop --locale en -o .
```

1. **What should this rule check?** Enter “Flag `defer` directly inside a `for` loop, but allow it inside an anonymous function within the loop.”
2. **Invalid case:** Paste `for { defer x() }` and press Enter. Press Enter again on an empty line to continue.
3. **Valid case:** Paste `for { func() { defer x() }() }` and submit it the same way.
4. Choose **Generate the rule**. Once validation passes, choose **Save the rule bundle**.

The `-o .` option saves an extra copy in `./no-defer-in-loop/`. It contains the rule (`rule.yml`), the test cases (`test.yml`), and your original convention (`spec.md`). To scan the current project, run:

```sh
ast-grep scan -r ./no-defer-in-loop/rule.yml .
```

Go is the default. For Java or Kotlin, add `--lang java` or `--lang kotlin` to `new`. Neither requires a JDK or a Kotlin compiler. The `--locale` flag controls the interface language, which defaults to English.

## Fix false positives and missed matches

Open the same copy you used for the scan:

```sh
vicruleforge refine ./no-defer-in-loop --locale en
```

Add a false positive as a **valid case** and a missed match as an **invalid case**. VicRuleForge reruns all cases against the existing rule and asks the model to revise it only if a case fails. Saving updates only the copy you opened, not the primary bundle.

## Data and privacy

When you generate or refine a rule, VicRuleForge may send your convention, code examples, rule, and failing cases to the configured model provider. Local drafts and run logs can also contain source code. Run `vicruleforge info` to locate the data directory. If others only need to scan code, review and share just `rule.yml`.

**Further reading (in Chinese):** [User guide](./docs/usage.md) · [Source snippets and AI-generated cases](./docs/usage.md#使用) · [Resume a draft](./docs/usage.md#管理草稿) · [Non-interactive mode](./docs/usage.md#非交互运行)
