# VicRuleForge user guide

**English** · [简体中文](./usage.md)

[Home](../README.en.md) · [Install](#install) · [Configuration](#configuration) · [Interactive wizard](#interactive-wizard) · [Non-interactive mode](#non-interactive-mode) · [Exit codes](#exit-codes) · [Development](#development)

## Install

### Build a local binary

Use **Go 1.25.14 or later** to build a binary you can try without changing your `PATH`. If you already have the source, run just the last command from the repository root.

```sh
git clone https://github.com/victorljii/vicruleforge.git
cd vicruleforge
go build -o ./bin/ ./cmd/vicruleforge
```

Keep the trailing slash in `./bin/` so Go treats it as a directory and names the binary for your platform. If you have [GNU Make](https://www.gnu.org/software/make/), you can replace the last command with `make build`. Use `make build BINDIR=dist` to write the binary to `dist/` instead.

Check the default build from the repository root. These commands don't require ast-grep or a model:

- **macOS / Linux:** `./bin/vicruleforge --help`
- **Windows PowerShell:** `.\bin\vicruleforge.exe --help`

The binary runs without Go or Make. To use the commands below from other projects, add the absolute path of your `bin` directory to `PATH`, or replace `vicruleforge` with the full path to the executable.

Portable installations normally store configuration, bundles, drafts, and logs alongside the executable. Run `vicruleforge info` to check the [data directory](#data-directory). When upgrading, replace just the executable, not the entire `bin/` directory. Set `VICRULEFORGE_HOME` to store data separately.

### Other installation options

To install into Go's binary directory, run `go install ./cmd/vicruleforge` from the repository root. Add `GOBIN` (by default, the `bin` directory under `GOPATH`) to your `PATH`.

If Go can access the remote module, you can install it without cloning the repository:

```sh
go install github.com/victorljii/vicruleforge/cmd/vicruleforge@latest
```

### Install ast-grep

Generating and validating rules requires [ast-grep 0.51.3 or later](https://ast-grep.github.io/guide/quick-start.html#installation). Check the installed version with `ast-grep --version`.

If you have multiple versions on your `PATH`, set `VICRULEFORGE_ASTGREP` to the full path of the native executable. On Windows, point it to `ast-grep.exe`, not a `.cmd` or `.bat` wrapper. This setting affects VicRuleForge only. When running ast-grep yourself, use the command on your `PATH` or specify the full path.

## Interface language

The interface defaults to English (`en`) regardless of your operating system's language. To use Simplified Chinese by default, add `locale: zh-CN` to `config.yaml` in your [data directory](#data-directory). To override the language for one command, use `--locale`:

```sh
vicruleforge --locale zh-CN --help
vicruleforge new no-db-in-loop --lang java --locale en
vicruleforge draft list --locale zh-CN
```

VicRuleForge uses the first nonempty value in this order: `--locale`, `VICRULEFORGE_LOCALE`, `locale` in the current directory's `.vicruleforge.yaml`, `locale` in the data directory's `config.yaml`, then English. `en-US` matches `en`, and `zh` matches `zh-CN`. An unsupported locale produces a warning on stderr and falls back to English. Missing translations also fall back to English.

`--locale` controls help, prompts, progress, diagnostics, and AI explanations for new requests. `--lang` selects the programming language. The model is asked to write the `message` in `rule.yml` in the language of your specification. For example, a Chinese specification calls for a Chinese diagnostic even when the interface is in English. Switching locales doesn't translate or rewrite existing bundles, drafts, code, or logs.

## How rules are generated

`vicruleforge new <rule-name>` asks for a specification, an optional purpose, and examples, then runs these steps:

1. **Prepare examples.** Wrap snippets in a package, class, or function as needed and check their syntax. You can also supply complete source files.
2. **Check feasibility.** The model checks whether an abstract syntax tree (AST) can express the convention. It can reject checks that need type information, data flow, or cross-file analysis.
3. **Generate a rule.** The model uses the actual syntax trees to write the rule and suggest additional valid and invalid cases.
4. **Validate each case.** A missed violation is a false negative. A match on valid code is a false positive.
5. **Repair the rule.** The model receives failing cases, syntax trees, and summaries of the last three validation attempts. Test cases stay fixed during repair. If a candidate rule is rejected, the next request includes both the rejection reason and the failing cases from the last scan.

After validation, you can save a self-contained bundle: `rule.yml` holds the rule, `test.yml` holds the examples, and `spec.md` records the purpose, original specification, and later additions. Copy the entire bundle to continue working on another machine. Drafts and run logs aren't required.

- The required specification (`--spec`) and any later additions define what to check. The optional purpose (`--purpose`) tells the model why the check matters. It can't replace the specification or expand its scope.

## Interactive wizard

After [installing the CLI](#install) and [configuring a model](#configuration), try one of these commands:

```sh
vicruleforge new no-defer-in-loop
vicruleforge new no-db-in-loop --lang java
vicruleforge new no-println --lang kotlin
```

For Java, try “Do not call `repo.save` directly inside a regular or enhanced `for` loop.” Use `for (User u : users) { repo.save(u); }` as an invalid case and `repo.save(u);` as a valid one. For Kotlin, you can paste `fun greet() { println("hello") }` or reference a `.kt` file.

The rule name is its ID. Start with a lowercase letter or digit and use only lowercase letters, digits, and hyphens.

1. **Describe the rule.** Press Enter to submit. Use Alt+Enter or Ctrl+J to insert a newline.
2. **Explain the purpose (optional).** Press Enter on an empty line to skip it. Supplying `--purpose`, even `--purpose=`, skips this prompt. You can edit the purpose in the review menu.
3. **Add at least one invalid case.** Paste code, reference a file, or enter `?ai` to generate examples. Submit one case at a time. Press Enter on an empty input to continue.
4. **Add valid cases.** Use the same input methods. This step is optional but helps catch false positives.
5. **Generate the rule.** Follow the progress in the terminal. If generation fails, edit the specification, purpose, or cases and try again.
6. **Save the rule bundle.** The primary copy goes to `bundles/<rule-name>/` in your data directory. You can save an extra copy in the current directory or elsewhere. To keep working before saving, choose **Refine the current rule**.

### Reference source files

| Input | Code to use |
| :--- | :--- |
| `@service/user.go` | The whole file |
| `@service/user.go#12` | Line 12 |
| `@service/user.go#12-20` | Lines 12 through 20, also written `#L12-L20` |
| `@"my dir/a.go"#3-5` | Lines 3 through 5 of a file whose path contains spaces |

Type `@` to list subdirectories and files for the target language: `.go` for Go, `.java` for Java, and `.kt` or `.kts` for Kotlin. Keep typing to filter, use the arrow keys to select, and press Tab to confirm. A range such as `@src/UserService.java#12-20` must contain a complete snippet. You can also paste methods starting with annotations such as `@Override` or `@Test`.

Terminals that support bracketed paste send a multiline snippet as one input. In other terminals, the wizard treats Enter events arriving in quick succession with other keystrokes as newlines to avoid submitting a partial paste.

### Generate examples with AI

Enter `?ai` at a case prompt, or choose **Generate invalid cases with AI** or **Generate valid cases with AI** from the review menu. The model uses your specification and existing examples to suggest four new cases per batch. For valid cases, it favors code that looks like a violation but should pass.

Keep, edit, or discard each suggestion. You can request another batch with a hint such as “Show more cases nested inside `if` statements.” Review each one carefully: accepted suggestions count as expected behavior, just like examples you wrote yourself.

### Manage and refine rule bundles

```sh
vicruleforge info
vicruleforge list
vicruleforge show no-db-in-loop
vicruleforge refine no-db-in-loop
vicruleforge refine ./other-project/no-db-in-loop
vicruleforge delete no-db-in-loop
```

`info` shows the active directories, global configuration path, and rule and draft counts. `list` and `show` inspect primary bundles. `delete` defaults to cancellation and removes only the named primary bundle after confirmation. Independent copies, drafts, and logs stay intact. For scripts, use `delete <rule-name> --yes`. These four management commands need neither a model nor ast-grep.

`refine` accepts a rule name or a bundle directory. A bare name selects the primary bundle. For another copy, use an absolute path or a relative path starting with `./` or `.\`. **Only the copy you open is updated.** Copies don't sync automatically. Before overwriting or deleting a bundle, VicRuleForge checks that it contains exactly the three expected files.

1. Report a missed violation by adding an invalid case. Report a false positive by adding a valid case. You can replace the entire purpose or append requirements one at a time without changing the original specification.
2. Choose **Verify and improve the current rule**. VicRuleForge tests the existing rule against all old and new cases before asking the model to repair it. The model can't remove existing cases. If you only edit the purpose or append requirements and all cases pass, saving updates `spec.md` without rewriting the rule.
3. Review changes to the three files, keep editing, or save. If interrupted before saving, repeat the same `refine` command to resume. VicRuleForge won't overwrite a source bundle that changed in the meantime. Each rule name can have only one draft at a time.

By default, `new` and `refine` allow up to three automatic repair rounds for false positives or missed matches. A separate budget of two corrections per run applies to rules rejected for YAML, field, or ast-grep validation errors. `--max-repair 0` disables both. Network errors don't trigger rule corrections.

When a limit is reached, the wizard offers one more attempt with a repair hint, the current candidate rule, and the same test cases. For example: “Check that the declaration and reference bind to the same variable. There's a block between the method body and the declaration.” Leave the prompt blank to return to the failure menu. The hint goes to the model and the run log, not `spec.md`. Non-interactive runs don't prompt for hints.

For non-interactive refinement, `--yes` confirms that VicRuleForge may update the specified bundle after validation:

```sh
vicruleforge refine no-db-in-loop --bad missed.java --good allowed.java --spec "Also check enhanced for loops" --yes
vicruleforge refine no-db-in-loop --severity error --max-repair 0 --yes
vicruleforge refine no-defer-in-loop --purpose "Release resources on each iteration" --yes
vicruleforge refine no-defer-in-loop --purpose= --yes
```

`refine --max-repair 0` runs only local validation, without model repairs or AI suggestions. If validation fails, the original bundle stays intact.

Older standalone YAML files aren't imported automatically. To keep refining an old rule, **copy** the rule and its tests into a dedicated directory as `rule.yml` and `test.yml`, add the original specification as `spec.md`, and run `vicruleforge refine <directory>`.

### `spec.md` format

The file must start with `## Purpose` or `## Specification`. Only the following level-two headings are allowed, in this order. Each must match the entire line exactly, regardless of the interface language:

1. `## Purpose`: Optional. Omit the whole section if the purpose is empty after trimming whitespace.
2. `## Specification`: Required exactly once. The original specification must contain non-whitespace text.
3. `## Additional specification`: Omit this section unless there are additions. It must contain at least one list item starting with `- `. Each new requirement adds one item. Indent continuation lines by two spaces.

No line in the purpose, specification, or additions may start with `## `. Legacy plain-text `spec.md` files aren't supported. There's no fallback parser or automatic migration. `list` won't show these bundles as usable primary bundles.

### Manage drafts

The wizard saves a draft after each completed step. After Ctrl+C, rerun `vicruleforge new <rule-name>` to resume, start under a different name, or overwrite the draft. Resuming preserves the target language. Older drafts without a language default to Go.

```sh
vicruleforge draft list
vicruleforge draft delete no-db-in-loop
```

`draft list` shows the most recently updated drafts first, including the rule name, language, valid and invalid case counts, and the command to resume (`new` or `refine`). It marks corrupt drafts. `draft delete` asks for confirmation. Enter or Ctrl+C keeps the draft; use `--yes` in scripts to skip confirmation. Neither command requires a model or ast-grep, and neither deletes saved bundles.

To replace a Go draft created by mistake, run `vicruleforge new no-db-in-loop --lang java`, choose **Overwrite the existing draft and start over**, and confirm. **Ctrl+C preserves the old draft until you submit the new specification.** Submitting replaces its specification, cases, and generated results. If you supplied a nonempty `--spec`, confirmation replaces the draft immediately. Starting over defaults to Go unless you pass `--lang`. Non-interactive generation leaves drafts alone.

Resuming uses the draft's specification, purpose, and cases. It doesn't merge new inputs from the command line. If you already entered or skipped the purpose, the wizard won't ask again. Saving a bundle clears the current draft. To resume refinement of a primary bundle, run `vicruleforge refine <rule-name>`.

### Non-interactive mode

For `new`, supply `--spec` together with at least one `--bad` file or with `--yes` to skip the wizard. On success, VicRuleForge saves the primary bundle and writes both YAML files to stdout. Progress and save paths go to stderr.

```sh
vicruleforge new no-defer-in-loop --spec "Do not defer directly inside a loop" \
  --bad bad.go --good good.go
vicruleforge new no-println --lang kotlin --spec "Do not call println" \
  --bad Bad.kt --good Good.kt
```

These examples use shell line continuations. In PowerShell, put each command on one line or replace the trailing backslash with a backtick.

Both `new` and `refine` accept `-o <directory>` or `--output <directory>` to save an extra copy under `<directory>/<rule-name>/`. If that copy fails, the command reports an error but doesn't roll back the saved bundle. Non-interactive `new` refuses to replace an existing bundle unless you explicitly pass `--overwrite`. This applies to both the primary and extra copies. `new --yes` doesn't authorize overwriting. Without a terminal, missing input produces an error instead of a prompt.

Common `new` options:

| Option | Meaning | Default |
| :--- | :--- | :--- |
| `--lang` | Target language: `go`, `java`, or `kotlin` | `go` for new rules; the saved language when resuming |
| `--spec` | The convention to check | Prompt in the wizard |
| `--purpose` | Why the rule matters | Empty in non-interactive mode; prompt in the wizard |
| `--bad` | File containing a violation; repeatable | Prompt in the wizard |
| `--good` | File containing valid code; repeatable | Prompt in the wizard |
| `--yes` | Skip the wizard, even without `--bad` | Off |
| `--severity` | `error`, `warning`, `info`, or `hint` | Chosen by the model |
| `--max-repair` | Automatic repair rounds for missed matches and false positives; `0` disables repairs | `3` |
| `--model` | Model name, overriding the environment | `VICRULEFORGE_MODEL`, then configuration files |

Without invalid cases, validation relies on model-generated examples alone. Without valid cases, you can't check for false positives on code you want to allow.

### Data directory

Run `vicruleforge info` to see the active location. `VICRULEFORGE_HOME` takes precedence when set. Portable builds otherwise use the directory containing the executable, such as `bin/`, not the working directory.

```text
<data-directory>/
  config.yaml                         Optional global configuration
  bundles/<rule-name>/
    rule.yml
    test.yml
    spec.md
  drafts/<rule-name>/draft.json       Unfinished creation or refinement
  runs/<rule-name>/<timestamp>-<op>/  Per-stage JSON records
```

If the installation directory isn't writable or is a recognized system, shared, or Go installation path, VicRuleForge falls back to the user configuration directory:

- Windows: `%AppData%\vicruleforge\`
- Linux: `~/.config/vicruleforge/`
- macOS: `~/Library/Application Support/vicruleforge/`

Upgrades don't copy, move, or delete older data. If a portable installation has no `config.yaml`, VicRuleForge tries the previous user configuration directory. To keep using existing drafts and logs, point `VICRULEFORGE_HOME` to the old directory. For example, in PowerShell, run `$env:VICRULEFORGE_HOME = "$env:APPDATA\vicruleforge"` and check with `vicruleforge info`. This changes the location of all data, not just the configuration file.

### Configuration

VicRuleForge resolves each model setting in the following order, highest priority first:

1. The `--model` flag for the model name.
2. The `OPENAI_API_KEY`, `OPENAI_BASE_URL`, and `VICRULEFORGE_MODEL` environment variables.
3. `.vicruleforge.yaml` in the current working directory.
4. `config.yaml` in the data directory.

Both files use the same format:

```yaml
base_url: https://api.openai.com/v1
model: "replace-with-your-model-name"
locale: en
```

Use `OPENAI_API_KEY` for your API key. If you use the `api_key` field instead, keep that file out of version control. The default `base_url` is `https://api.openai.com/v1`. The client appends `/chat/completions`.

## Exit codes

| Code | Meaning |
| :--- | :--- |
| `0` | Success. For generation or refinement, the rule passed validation and was saved. |
| `1` | Configuration, environment, or internal error. |
| `2` | The model determined that an AST rule can't express the convention. |
| `3` | Validation still failed after the available repair attempts. |
| `4` | The wizard exited early with a saved draft. |

## Scan with a saved rule

VicRuleForge doesn't manage your target project's layout or configuration. You only need `rule.yml` to scan code. For example, from the data directory, replace `./your-project` with the path to your code:

```sh
ast-grep scan -r bundles/no-defer-in-loop/rule.yml ./your-project
```

## Run logs

Generation, refinement, and AI suggestions write to `runs/<rule-name>/<timestamp>-new/`, `-refine/`, and `-suggest/`, respectively. Logs include stage inputs and outputs, model requests and responses, and ast-grep invocations. Runs with the same name in the same second get suffixes such as `-2` and `-3` instead of overwriting earlier records.

## Data and privacy

For feasibility checks, rule generation, repairs, and AI case suggestions, VicRuleForge sends the original specification and all additions to the provider configured by `base_url` (OpenAI by default). It includes the purpose separately only when nonempty. Requests may also contain the rule, code samples, and failing cases.

The API key is used only in the request header. Logs and drafts contain code and inherit the data directory's permissions on Windows. Use a private, writable directory. Don't commit or share the entire installation directory. Review `test.yml` and `spec.md` before sharing a bundle.

## Current limitations

VicRuleForge doesn't yet support:

- Backtesting rules on a repository and reviewing matches interactively.
- Generating automatic edits with `fix`.
- Turning documents such as `CLAUDE.md` or commit diffs into rules.

## Development

### Use GNU Make

These shortcuts require GNU Make. On Windows, you can install it with `choco install make` or `scoop install make`. You don't need Make to [build the binary](#build-a-local-binary).

```sh
make build    # Build into bin/
make test     # Run tests
make vet      # Run static checks
```

`make run` builds the CLI and uses the local binary to create a rule:

```sh
make run ID=no-defer-in-loop
make run ID=no-db-in-loop TARGET_LANG=java
make run ID=no-defer-in-loop SPEC="Do not defer directly inside a loop" BAD=bad.go GOOD=good.go
```

### Add an interface language

Copy `internal/i18n/locales/en.yaml` into the same directory under a canonical BCP 47 language tag such as `ja.yaml`. Keep message keys and named parameters such as `{{.Name}}` intact. Translate complete sentences. For quantities, use `{{.Count}}`, include the plural forms required by the target language, and keep `other`. Run `go test ./internal/i18n` to check keys, parameters, and templates, then rebuild. The CLI discovers embedded locale files automatically. No command changes or separate language packs are needed.

### Run tests

```sh
go test ./...
```

Tests that require a real ast-grep binary skip when it's missing. Set `VICRULEFORGE_REQUIRE_ASTGREP=1` in CI to fail when the binary is missing or too old.

See the [Go rule scan tests](../internal/astgrep/integration_test.go) and [false positive repair tests](../internal/pipeline/pipeline_test.go). The latter use scripted model responses and don't require an online provider.
