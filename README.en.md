![VicRuleForge Go example: calls deferred directly in a loop accumulate until the outer function returns. Inside an immediately invoked closure, x() runs on each iteration.](./assets/readme/hero.en.svg)

**English** · [简体中文](./README.md)

### VicRuleForge turns a coding convention and a set of valid and invalid examples into a runnable [ast-grep](https://ast-grep.github.io/) rule.

VicRuleForge generates ast-grep rules for **Go, Java, and Kotlin**.

## Install

**Prerequisites**

- **Go ≥ 1.25.14** to build and install VicRuleForge.
- **[ast-grep](https://ast-grep.github.io/) ≥ 0.51.3**. Add its directory to `PATH` or set `VICRULEFORGE_ASTGREP` to the full path of the executable. On Windows, use the native `ast-grep.exe`.

We recommend building from source:

```sh
git clone https://github.com/victorljii/vicruleforge.git
cd vicruleforge
go build -o ./bin/ ./cmd/vicruleforge
```

Add the resulting `bin` directory to `PATH` to run `vicruleforge` from other projects. Alternatively, run `go install ./cmd/vicruleforge` from the repository root. [See installation details](./docs/usage.en.md#install).

## Create your first rule

Configure the model with YAML. Run `vicruleforge info` to find the global configuration path, then create or edit `config.yaml`:

```yaml
api_key: "your-api-key"
model: "your-model-name"
base_url: https://api.openai.com/v1  # Optional when using OpenAI
```

You can also use [environment variables](./docs/usage.en.md#configuration). Don't commit files containing API keys.

Create the `no-defer-in-loop` rule:

```sh
vicruleforge new no-defer-in-loop -o . --lang go --purpose "Avoid holding resources until the function returns"
```

The required specification defines what to check. The optional `--purpose` tells the model why the check matters. If you omit it, the wizard asks for the purpose after the specification. Press Enter on an empty line to skip it.

1. Specification
   ```text
   Disallow defer directly inside a for loop, but allow it inside an anonymous function within the loop.
   ```
2. Invalid case
   ```go
   for {
       defer x()
   }
   ```
3. Valid case
   ```go
   for {
       func() {
           defer x()
       }()
   }
   ```
4. Choose **Generate the rule**. Once validation passes, choose **Save the rule bundle**.

`-o .` saves an extra copy in `./no-defer-in-loop/`. It contains the rule (`rule.yml`), the test cases (`test.yml`), and the purpose, original specification, and later additions (`spec.md`). Legacy plain-text `spec.md` files are no longer supported. [See the file format](./docs/usage.en.md#specmd-format).

To scan a project, run:

```sh
ast-grep scan -r ./no-defer-in-loop/rule.yml /path/to/project
```

## Refine a rule to fix false positives and false negatives

```sh
vicruleforge refine no-defer-in-loop
```

Add false positives as **valid cases** and missed violations as **invalid cases**. `refine` only updates the primary bundle managed by VicRuleForge, by rule name. You can export a copy to your project when saving. Existing copies don't sync automatically.

In the wizard, you can edit the purpose or add requirements one at a time. In non-interactive mode, use `vicruleforge refine no-defer-in-loop --purpose "Release resources on each iteration" --yes` to replace the purpose or `--purpose=` to clear it. `--spec` appends one requirement without changing the original specification.

You can also export from the saved primary bundle at any time without regenerating it. Choose one of these layouts:

```sh
# Complete bundle: rule, tests, and specification
vicruleforge export no-defer-in-loop -o .

# ast-grep project: rules/no-defer-in-loop.yml and rule-tests/no-defer-in-loop-test.yml
vicruleforge export no-defer-in-loop --rule-dir rules --test-dir rule-tests
```

Existing files aren't overwritten by default. Scripts must pass `--overwrite` to replace them. Project export replaces files by path without checking their IDs. [Learn about exporting bundles](./docs/usage.en.md#export-a-rule-bundle).

## Contributing

Help us improve VicRuleForge!

- **Report an issue:** Include the target language, the rule description, a minimal example with sensitive details removed, and the expected and actual results.
- **Contribute changes:** Add test cases, improve documentation or translations, fix bugs, or build new features.

---

For more guidance, see the [user guide](./docs/usage.en.md).
