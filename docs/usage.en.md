# VicRuleForge user guide

**English** · [简体中文](./usage.md)

[Home](../README.en.md) · [Install](#install) · [Configuration](#configuration) · [Interface language](#interface-language) · [Quick start](#quick-start) · [Generation and validation](#how-rules-are-generated)

[Interactive wizard](#interactive-wizard) · [Bundles](#manage-and-refine-rule-bundles) · [Export](#export-a-rule-bundle) · [Drafts](#manage-drafts) · [Command reference](#non-interactive-mode) · [Scanning and CI](#scan-with-a-saved-rule)

[Data directory](#data-directory) · [Run logs](#run-logs) · [Privacy](#data-and-privacy) · [Troubleshooting](#troubleshooting) · [Exit codes](#exit-codes) · [Limitations](#current-limitations) · [Development](#development)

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

## Configuration

`new` requires **an API key and a model name**, even with `--max-repair 0`. By default, `refine` also loads the model configuration before validation. To validate an existing rule locally, use `refine <rule-name> --max-repair 0`. Scanning with ast-grep alone doesn't require a model.

### Set variables for the current session

Replace the model name with one your provider supports. The prompts below keep the key out of your shell history.

PowerShell 7:

```powershell
$env:OPENAI_API_KEY = Read-Host "API key" -MaskInput
$env:VICRULEFORGE_MODEL = "your-model-name"
$env:OPENAI_BASE_URL = "https://api.openai.com/v1"
```

Bash:

```bash
read -rsp "API key: " OPENAI_API_KEY; echo
export OPENAI_API_KEY
export VICRULEFORGE_MODEL="your-model-name"
export OPENAI_BASE_URL="https://api.openai.com/v1"
```

### Configuration files and precedence

Run `vicruleforge info` to locate the global file. For each setting, VicRuleForge uses the first nonempty value in this order:

1. The `--model` flag for the model name.
2. The `OPENAI_API_KEY`, `OPENAI_BASE_URL`, and `VICRULEFORGE_MODEL` environment variables.
3. `.vicruleforge.yaml` in the current working directory.
4. `config.yaml` in the [data directory](#data-directory).

Both files use the same format. This example keeps the key in the environment. If you use the `api_key` field instead, don't commit or share the file.

```yaml
base_url: https://api.openai.com/v1
model: "your-model-name"
locale: en
```

### Model compatibility

Use a service compatible with OpenAI Chat Completions. The default `base_url` is `https://api.openai.com/v1`. The client appends `/chat/completions`, so don't include that suffix. For another provider, check that the URL, key, and model name all belong to that provider.

The client requests strict `json_schema` output first. It falls back to `json_object` only when an HTTP 400 response body mentions `response_format` or `json_schema`. Each HTTP request has a five-minute timeout. For 429 or 5xx responses, the client retries up to three times, waiting 1, 2, and 4 seconds. If the model's JSON fails a stage's validation, the client sends the error back and asks once more. These retries don't count toward rule repairs.

## Interface language

The interface defaults to English (`en`) regardless of your operating system's language. To use Simplified Chinese by default, add `locale: zh-CN` to `config.yaml` in your [data directory](#data-directory). To override the language for one command, use `--locale`:

```sh
vicruleforge --locale zh-CN --help
vicruleforge new no-db-in-loop --lang java --locale en
vicruleforge draft list --locale zh-CN
```

VicRuleForge uses the first nonempty value in this order: `--locale`, `VICRULEFORGE_LOCALE`, `locale` in the current directory's `.vicruleforge.yaml`, `locale` in the data directory's `config.yaml`, then English. `en-US` matches `en`, and `zh` matches `zh-CN`. An unsupported locale produces a warning on stderr and falls back to English. Missing translations also fall back to English.

`--locale` controls help, prompts, progress, diagnostics, and AI explanations for new requests. `--lang` selects the programming language. The model is asked to write the `message` in `rule.yml` in the language of your specification. For example, a Chinese specification calls for a Chinese diagnostic even when the interface is in English. Switching locales doesn't translate or rewrite existing bundles, drafts, code, or logs.

## Quick start

After configuring the model, try a Go rule in an empty directory: disallow `defer` directly in a loop body but allow it inside an anonymous function called on each iteration. Create these three files. Keep the third one out of the generation request.

`bad.go` (invalid):

```go
package demo
func bad() { for i := 0; i < 3; i++ { defer println(i) } }
```

`good.go` (valid):

```go
package demo
func good() { for i := 0; i < 3; i++ { func() { defer println(i) }() } }
```

`check.go` (a different loop and function name to test for missed violations):

```go
package demo
func check(xs []int) { for _, x := range xs { defer consume(x) } }
func consume(int) {}
```

Generate the rule from the first two files and inspect the primary bundle. `-o .` also creates an independent copy in the current directory. If that rule already exists, choose an unused ID and substitute it in the commands and paths below.

```sh
vicruleforge new no-defer-in-loop --spec "Disallow defer directly inside for loops, but allow it inside anonymous functions in the loop" --purpose "Avoid holding resources until the function returns" --bad bad.go --good good.go -o .
vicruleforge show no-defer-in-loop
ast-grep scan -r ./no-defer-in-loop/rule.yml bad.go good.go check.go
```

Expect one match each in `bad.go` and `check.go`, and none in `good.go`. If the rule misses `check.go`, add it as an invalid case to **the primary bundle**. Once validation passes, export to the current directory, confirm replacement of the previous copy, and scan again:

```sh
vicruleforge refine no-defer-in-loop --bad check.go --yes
vicruleforge export no-defer-in-loop -o .
ast-grep scan -r ./no-defer-in-loop/rule.yml bad.go good.go check.go
```

For a false positive in your project, isolate the permitted code in `allowed.go` and use `--good allowed.go` instead. Skip refinement if the matches are correct. Scripts can also [export as part of refinement](#export-a-rule-bundle).

## How rules are generated

`vicruleforge new <rule-name>` asks for a specification, an optional purpose, and examples, then runs these steps:

1. **Prepare examples.** Wrap snippets in a package, class, or function as needed and check their syntax. You can also supply complete source files.
2. **Check feasibility.** The model determines whether an abstract syntax tree (AST) can express the convention. `expressible` means it can. With `partial`, the CLI reports the limitations the model identified and continues. Only `unexpressible` stops generation at this step.
3. **Generate a rule.** The model uses the actual syntax trees to write the rule and suggest additional valid and invalid cases.
4. **Validate each case.** Each case is scanned as a separate file. An invalid case needs at least one match; zero means a false negative. A valid case needs zero matches; any match is a false positive. Validation doesn't check the exact line or match count.
5. **Repair the rule.** The model receives failing cases, syntax trees, and summaries of the last three validation attempts. Test cases stay fixed during repair. If a candidate rule is rejected, the next request includes both the rejection reason and the failing cases from the last scan.

After validation, you can save a self-contained bundle: `rule.yml` holds the rule, `test.yml` holds the examples, and `spec.md` records the purpose, original specification, and later additions. To continue refining on another machine, [move a copy into its primary bundle directory](#migrate-an-existing-rule). Drafts and run logs aren't required.

### Write effective specifications and cases

- The required specification (`--spec`) and any later additions define what to check. The optional purpose (`--purpose`) tells the model why the check matters. It can't replace the specification or expand its scope.
- Describe visible syntax and exceptions. “Don't call `repo.save` directly in a loop body” is more precise than “Don't write to the database in a loop.” Resolving receiver types, tracking data flow, or following calls across files usually requires more than an AST.
- Test one scenario per case. If a file contains two violations, matching only one, or even matching unrelated code in that file, is enough for an invalid case to pass.
- Use similar valid and invalid cases to define the boundary. Vary names, nesting, and syntax. Scan some code you didn't use for generation and check where the rule matches. Passing the cases doesn't guarantee that the rule will catch every violation or avoid false positives in your project.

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

Enter `?ai` at a case prompt, or choose **Generate invalid cases with AI** or **Generate valid cases with AI** from the review menu. Each batch requests four new cases based on your specification and existing examples. For valid cases, the model favors code that looks like a violation but should pass.

Keep, edit, or discard each suggestion. You can request another batch with a hint such as “Show more cases nested inside `if` statements.” Review each one carefully: accepted suggestions count as expected behavior, just like examples you wrote yourself.

## Manage and refine rule bundles

```sh
vicruleforge info
vicruleforge list
vicruleforge show no-db-in-loop
vicruleforge export no-db-in-loop -o ./other-project
vicruleforge delete no-db-in-loop
```

`info` shows the active directories, global configuration path, and rule and draft counts. `list` and `show` inspect primary bundles, and `export` saves a copy. `delete` defaults to cancellation and removes only the named primary bundle after confirmation. Independent copies, drafts, and logs stay intact. For scripts, use `delete <rule-name> --yes`. These five management commands need neither a model nor ast-grep.

**`refine` accepts a rule name, not a directory path.** It always works from the primary bundle in `bundles/<rule-name>/` under the data directory. Project copies don't sync automatically, and manual edits to a copy don't change the primary bundle.

Choose one of the following commands. `-o` sets the export destination after saving the primary bundle. It never selects the source for refinement.

```sh
# Decide whether to export after saving the primary bundle in the wizard
vicruleforge refine no-db-in-loop

# Export to ./other-project/no-db-in-loop/ after saving the primary bundle
vicruleforge refine no-db-in-loop -o ./other-project
```

The wizard starts from the primary bundle or resumes its draft. It doesn't merge `--purpose`, `--spec`, `--bad`, or `--good` from the command line.

1. Report a missed violation by adding an invalid case. Report a false positive by adding a valid case. You can replace the entire purpose or append requirements one at a time without changing the original specification.
2. Choose **Verify and improve the current rule**. VicRuleForge tests the existing rule against all old and new cases before asking the model to repair it. The model can't remove existing cases. If you only edit the purpose or append requirements and all cases pass, saving updates `spec.md` without rewriting the rule.
3. Review changes to the three files, keep editing, or save. If interrupted before saving, repeat the same `refine` command to resume. VicRuleForge won't overwrite a source bundle that changed in the meantime. Each rule name can have only one draft at a time.

By default, `new` and `refine` allow up to three automatic repair rounds for false positives or missed matches. A separate budget of two corrections per run applies to rules rejected for YAML, field, or ast-grep validation errors. `--max-repair 0` disables both. Network errors don't trigger rule corrections.

With repairs enabled, reaching a limit gives you one more attempt in the wizard with a repair hint, the current candidate rule, and the same test cases. For example: “Check that the declaration and reference bind to the same variable. There's a block between the method body and the declaration.” Leave the prompt blank to return to the failure menu. The hint goes to the model and the run log, not `spec.md`. Non-interactive runs don't prompt for hints.

### Export a rule bundle

`export` uses the saved primary bundle. It doesn't read drafts, contact a model, invoke ast-grep, or create a run log. Choose a complete bundle for backup or migration, or [project export](#export-directly-to-an-ast-grep-project) to let ast-grep load the rule and its tests directly.

#### Export a complete bundle

```sh
vicruleforge export no-db-in-loop -o ./other-project
```

`-o` (`--output`) specifies the **parent directory**. The example copies `rule.yml`, `test.yml`, and `spec.md` unchanged into `./other-project/no-db-in-loop/`. The `new` and `refine` wizards also let you export a complete bundle after saving the primary bundle or specify a directory up front with `-o`.

If the destination copy exists, the CLI asks separately before replacing it. The default is to cancel, keeping the saved changes in the primary bundle and leaving the previous copy intact. Only a complete bundle with the same ID and exactly the three expected files can be replaced. Back up manual edits first. For scripts, see [Non-interactive export](#non-interactive-export).

#### Export directly to an ast-grep project

From the target project root, run:

```sh
vicruleforge export no-defer-in-loop --rule-dir rules --test-dir rule-tests
```

- `rule.yml` goes to `rules/no-defer-in-loop.yml`.
- `test.yml` goes to `rule-tests/no-defer-in-loop-test.yml`.
- This doesn't export `spec.md`, generate snapshots, or read or change `sgconfig.yml`.

Only `export` accepts `--rule-dir` and `--test-dir`. Supply both together, without `-o`. Paths can be absolute or relative to the working directory. Missing directories are created automatically. Use separate directories matching your project's [rule and test configuration](#multiple-rules-and-ci).

**Project export replaces files by path without checking the top-level `id` of existing files.** If either file exists, the CLI shows both paths and asks once before writing. The default is to cancel. Review both paths first: confirmation allows replacing even invalid YAML. Other files in the directories are left alone. If writing the second file fails, the CLI tries to restore the first. The primary bundle stays unchanged.

### Migrate an existing rule

Standalone YAML files and project copies aren't imported automatically. To migrate to a new machine, run `vicruleforge info` and check that no primary bundle or draft already uses the same name. Keep the originals. Put only these three regular files in `<data-directory>/bundles/<rule-name>/`. The directory name must match the rule ID. Avoid symlinks in the directory path:

- `rule.yml`: One YAML document containing `id`, `language`, `severity`, `message`, and a nonempty `rule`. The only other supported top-level fields are `constraints` and `utils`. Fields such as `fix`, `transform`, and `rewriters` aren't supported.
- `test.yml`: One YAML document with the same `id` as the rule. `invalid` and `valid` are lists of code strings for violations and allowed cases. Validation requires at least one invalid case.
- `spec.md`: The specification in the [format below](#specmd-format).

Run `vicruleforge list` to check that the primary bundle is recognized. Then run `vicruleforge refine <rule-name> --max-repair 0` and choose **Verify and improve the current rule** for local validation. If it passes, inspect the changes before deciding whether to save. For model repairs, configure a model and omit `--max-repair 0`.

### `spec.md` format

The file must start with `## Purpose` or `## Specification`. Only the following level-two headings are allowed, in this order. Each must match the entire line exactly, regardless of the interface language:

1. `## Purpose`: Optional. Omit the whole section if the purpose is empty after trimming whitespace.
2. `## Specification`: Required exactly once. The original specification must contain non-whitespace text.
3. `## Additional specification`: Omit this section unless there are additions. It must contain at least one list item starting with `- `. Each new requirement adds one item. Indent continuation lines by two spaces.

No line in the purpose, specification, or additions may start with `## `. Legacy plain-text `spec.md` files aren't supported. There's no fallback parser or automatic migration. `list` won't show these bundles as usable primary bundles.

For the `no-defer-in-loop` rule from the quick start, here's the complete `bundles/no-defer-in-loop/spec.md` after adding two requirements in separate `refine --spec` runs:

```markdown
## Purpose

Avoid holding resources until the function returns

## Specification

Disallow defer directly inside for loops, but allow it inside anonymous functions in the loop

## Additional specification

- Also check loops that iterate over collections using `range`.
- Check `if` branches inside the loop body too.
  For example, report `if err == nil { defer f.Close() }` as a violation.
```

## Manage drafts

The wizard saves a draft after each completed step. After Ctrl+C, rerun `vicruleforge new <rule-name>` to resume, start under a different name, or overwrite the draft. Resuming preserves the target language. Older drafts without a language default to Go.

```sh
vicruleforge draft list
vicruleforge draft delete no-db-in-loop
```

`draft list` shows the most recently updated drafts first, including the rule name, language, valid and invalid case counts, and the command to resume (`new` or `refine`). It marks corrupt drafts. `draft delete` asks for confirmation. Enter or Ctrl+C keeps the draft; use `--yes` in scripts to skip confirmation. Neither command requires a model or ast-grep, and neither deletes saved bundles.

To replace a Go draft created by mistake, run `vicruleforge new no-db-in-loop --lang java`, choose **Overwrite the existing draft and start over**, and confirm. **Ctrl+C preserves the old draft until you submit the new specification.** Submitting replaces its specification, cases, and generated results. If you supplied a nonempty `--spec`, confirmation replaces the draft immediately. Starting over defaults to Go unless you pass `--lang`. Non-interactive generation leaves drafts alone.

Resuming uses the draft's specification, purpose, and cases. It doesn't merge new inputs from the command line. If you already entered or skipped the purpose, the wizard won't ask again. Saving a bundle clears the current draft. To resume refinement of a primary bundle, run `vicruleforge refine <rule-name>`.

A **Legacy external draft** in `draft list` came from refining a project copy by path in an older version. VicRuleForge preserves it but won't resume it on the primary bundle. Back up `drafts/<rule-name>/draft.json` and the project copy, review the changes you want to keep, then decide whether to clear the conflict with `draft delete <rule-name>` and reapply the feedback to the primary bundle.

## Non-interactive mode

### Create a rule

To skip the wizard, `new` requires **a nonempty `--spec` plus at least one `--bad` file, or a nonempty `--spec` plus `--yes`**. `--yes` alone is an error. Without an interactive terminal, missing required input also produces an error.

```sh
vicruleforge new no-defer-in-loop --spec "Do not defer directly inside a loop" \
  --bad bad.go --good good.go
vicruleforge new no-println --lang kotlin --spec "Do not call println" \
  --bad Bad.kt --good Good.kt
```

In PowerShell, put each command on one line or replace the trailing backslash with a backtick. On success, `new` saves the primary bundle and prints both YAML files consecutively to stdout. Don't use the combined output as `rule.yml`; scan with the saved file.

| Option | Meaning | Default |
| :--- | :--- | :--- |
| `--lang` | Target language: `go`, `java`, or `kotlin` | `go` for new rules; the saved language when resuming |
| `--spec` | The convention to check | Prompt in the wizard |
| `--purpose` | Why the rule matters | Empty in non-interactive mode; prompt in the wizard |
| `--bad` | File containing a violation; repeatable | Prompt in the wizard |
| `--good` | File containing valid code; repeatable | Prompt in the wizard |
| `--yes` | Allow `--spec` without `--bad`; doesn't authorize overwriting | Off |
| `-o, --output` | Parent directory for an extra copy | No extra copy |
| `--overwrite` | Allow non-interactive creation to replace existing primary and extra bundles with the same ID | Off |
| `--severity` | `error`, `warning`, `info`, or `hint` | Chosen by the model |
| `--max-repair` | Automatic repair rounds for missed matches and false positives; `0` disables repairs | `3` |
| `--model` | Model for generation and repairs | `VICRULEFORGE_MODEL`, then configuration files |

Without invalid cases, validation relies on model-generated examples alone. Without valid cases, you can't check for false positives on code you want to allow.

### Refine a rule

```sh
vicruleforge refine no-db-in-loop --bad missed.java --good allowed.java --spec "Also check enhanced for loops" --yes
vicruleforge refine no-db-in-loop --severity error --max-repair 0 --yes
vicruleforge refine no-defer-in-loop --purpose "Release resources on each iteration" --yes
vicruleforge refine no-defer-in-loop --purpose= --yes
```

Non-interactive `refine` requires `--yes` **and** at least one change: `--bad`, `--good`, a nonempty `--spec`, `--purpose` (including `--purpose=`), or `--severity`. An existing draft with the same ID blocks the command. The primary bundle determines the language. `--lang` isn't supported.

| Option | Meaning |
| :--- | :--- |
| `--bad` / `--good` | Append files for missed violations / false positives; repeatable |
| `--spec` | Append one requirement without replacing the original specification |
| `--purpose` | Replace the entire purpose. Omit to keep it, or use `--purpose=` to clear it and remove the `## Purpose` section |
| `--severity` | Same values as `new`; keeps the existing severity if omitted |
| `--yes` | Update the primary bundle after validation without printing YAML to stdout |
| `-o, --output` | Parent directory for the copy exported after saving the primary bundle |
| `--overwrite` | Allow replacing a complete copy with the same ID; requires both `--yes` and `-o` |
| `--max-repair` | Defaults to 3. Use 0 for local validation without model repairs or AI suggestions |
| `--model` | Repair model, with the same precedence as `new` |

**Local validation isn't read-only.** The second example still saves the new severity if validation passes. `refine <rule-name> --max-repair 0 --yes` fails because it specifies no change. To inspect without saving, omit `--yes`, validate in the wizard, and exit without saving. This leaves a draft.

### Non-interactive export

`export` doesn't accept `--yes`. Use `-o` / `--output` for a complete bundle or both `--rule-dir` and `--test-dir` for project files. Omit `--overwrite` for a first export. Without an interactive terminal, the command fails if a target already exists and you haven't authorized replacement.

Each example below explicitly authorizes replacement. Choose the one that fits your situation:

```sh
# Already updated the primary bundle? Replace the copy without adding cases again
vicruleforge export no-db-in-loop -o ./other-project --overwrite

# Have a new case? Refine the primary bundle, then replace the copy after validation
vicruleforge refine no-db-in-loop --bad missed.java --yes -o ./other-project --overwrite

# Update just the rule and test files in an ast-grep project
vicruleforge export no-db-in-loop --rule-dir rules --test-dir rule-tests --overwrite
```

In the second command, `--yes` authorizes updating the primary bundle and `--overwrite` authorizes replacing the copy. All three commands report save paths on stderr and don't print YAML to stdout.

### Files and output

- `new` and `refine` take plain file paths for `--bad` and `--good`, with one case per file. `@path#line` references work only in the wizard.
- Progress and save paths go to stderr. `-o <directory>` writes an extra copy under `<directory>/<rule-name>/`. A destination identical to the saved bundle is skipped; a destination inside it is rejected.
- If the extra copy fails, the command reports an error without rolling back the primary bundle. Resolve the conflict and retry just `export` to avoid regenerating the rule or appending duplicate cases.

### Help and shell completion

```sh
vicruleforge --version
vicruleforge help
vicruleforge help refine
vicruleforge export --help
vicruleforge new --help
vicruleforge completion --help
vicruleforge completion powershell --help
```

`-v` means `--version`, and `-h` means `--help`. Replace `powershell` with `bash`, `zsh`, or `fish` for loading instructions. Omit `--help` to print the completion script. Add `--no-descriptions` to omit completion descriptions.

## Scan with a saved rule

### Scan with one rule

From the data directory, replace `./src` with the path to your source code. Scanning only requires ast-grep and `rule.yml`.

```sh
ast-grep scan -r bundles/no-defer-in-loop/rule.yml ./src
```

### Multiple rules and CI

Configure separate rule and test directories in `sgconfig.yml` at the project root. If you already have a configuration, pass the corresponding `ruleDirs` and `testConfigs[].testDir` paths to `export`. Keep test files out of the rule directory.

```yaml
ruleDirs:
  - rules
testConfigs:
  - testDir: rule-tests
```

After [exporting the project files](#export-directly-to-an-ast-grep-project), run these commands from the project root. The first checks the valid and invalid cases without requiring snapshots. The second checks rule and file discovery. Use the third in CI to block merges on any match.

```sh
ast-grep test -c sgconfig.yml --skip-snapshot-tests
ast-grep scan -c sgconfig.yml --inspect summary ./src
ast-grep scan -c sgconfig.yml --error ./src
```

`--error` treats all rules as errors for that scan only. Omit it to use each rule's severity. Commit the configuration, reviewed rules, and tests. Export again after each refinement. CI scans need no model key. The exit status comes from ast-grep.

## Data directory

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

To back up a finished rule, copy its entire bundle. For unfinished work, also back up `drafts/` and the corresponding source bundle. Use `delete` for a primary bundle and `draft delete` for a draft. You can manually remove old run directories from `runs/` once no process is writing to them and you no longer need them for troubleshooting.

## Run logs

Generation, refinement, and AI suggestions write to `runs/<rule-name>/<timestamp>-new/`, `-refine/`, and `-suggest/`, respectively. Logs include stage inputs and outputs, model requests and responses, and ast-grep invocations. Runs with the same name in the same second get suffixes such as `-2` and `-3` instead of overwriting earlier records.

If generation or refinement fails, open the directory printed on stderr. Records are numbered in order. Which files exist depends on how far the run got:

1. Read `*-error.json`, then the last `*-attempt.json` to distinguish a rejected rule from a failed case.
2. Look up failing case names in `*-cases.json` to see the code that was scanned. `*-astgrep.json` contains arguments and diagnostics.
3. For model issues, inspect the relevant `*-llm-*.json`. Check `*-triage.json` for feasibility and limitations. Argument or configuration errors may occur before logging starts.

## Data and privacy

For feasibility checks, rule generation, repairs, and AI case suggestions, VicRuleForge sends the original specification and all additions to the provider configured by `base_url` (OpenAI by default). It includes the purpose separately only when nonempty. Requests may also contain the rule, code samples, and failing cases.

The API key is used only in the request header. Logs and drafts contain code and inherit the data directory's permissions on Windows. Use a private, writable directory. Don't commit or share the entire installation directory. Review `test.yml` and `spec.md` before sharing a bundle.

Before running in an unfamiliar project, check the current directory's `.vicruleforge.yaml`, especially `base_url`. The project URL may be used with a key from your environment or global configuration.

## Troubleshooting

- **ast-grep missing or too old:** Check `ast-grep --version` and the binary selected by `VICRULEFORGE_ASTGREP`. The variable takes precedence over `PATH`. Windows requires a native `.exe`.
- **Unexpected configuration:** Check the directory with `vicruleforge info`, then inspect the environment and both YAML files in [precedence order](#configuration-files-and-precedence). `info` doesn't test model connectivity.
- **HTTP 400 / 401 / 429:** For 400, check the model name, endpoint path, and [structured output support](#model-compatibility). For 401, verify the key and service URL. If 429 persists after retries, check your quota or try again later.
- **Example syntax error:** Check the target language and case number in the diagnostic. Complete any unfinished statements or brackets. Don't cut off a method when selecting lines; try the full file if needed.
- **Repairs exhausted:** Check the [run logs](#run-logs) for missed violations, false positives, or rule errors. Resolve contradictory cases and add minimal examples that distinguish the two behaviors before retrying.
- **Existing bundle, conflicting draft, or changed source:** Run `list`, `show <rule-name>`, and `draft list`. Resume the original draft where possible. If the source changed, back up both versions before deciding whether to discard the draft and restart from the latest bundle. `--yes` doesn't force an overwrite.
- **Scan results unchanged after refinement:** Check the primary bundle with `show <rule-name>` and run `export` again. Check that `--rule-dir` and `--test-dir` point to the directories in your project configuration.

## Exit codes

These codes apply only to `vicruleforge`. In scripts, check `$LASTEXITCODE` in PowerShell or `$?` in Bash immediately after the command.

| Code | Meaning |
| :--- | :--- |
| `0` | Success. For generation or refinement, the rule passed validation and was saved. |
| `1` | Argument, configuration, environment, I/O, or other error. If an extra copy failed, the original bundle may already be updated. |
| `2` | The feasibility verdict was `unexpressible`, stopping generation. |
| `3` | Validation still failed, including when repairs were disabled. |
| `4` | The user exited the wizard early. Check `draft list` for resumable drafts. |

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
make install  # Build into bin/, then install to GOBIN (GOPATH/bin by default)
make test     # Run tests
make vet      # Run static checks
make fmt      # List files needing gofmt without modifying them
make clean    # Remove built executables with rm -f, keeping data
```

`make clean` requires `rm`. On Windows, use a shell such as Git Bash that provides it.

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
