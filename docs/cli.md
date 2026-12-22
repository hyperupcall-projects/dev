# CLI

`dev` is a personal development tool. It can:

- create new projects from templates (`dev new`)
- choose a license and write its text to `LICENSE` (`dev license`)
- lint a project and fix the configuration it finds wrong (`dev metalint`)
- lint a project with the configured linters (`dev lint`)
- format a project with the configured formatters (`dev format`)
- bump a project's version, then commit and tag it (`dev version`)
- manage many repositories, changelogs and maintenance tasks (`dev repos`, `dev changelog`, `dev task`)
- run a local web dashboard (`dev start-dev-server`)

You can change how a project is linted, formatted and versioned by adding a **`dev.toml`** file at the project's root. See [The `dev.toml` file](#the-devtoml-file).

---

## Running the tool

The entry point is `cli/dev.ts`, a [yargs](https://yargs.js.org) CLI. It runs on Node.js directly, with no build step:

```sh
node --run cli -- <command> [args]   # from this repository
dev <command> [args]                 # if `dev` is on your PATH
```

All commands accept this global option:

| Option         | Description                                                                           |
| -------------- | ------------------------------------------------------------------------------------- |
| `--dir <path>` | Run as if `dev` had been started in `<path>`. It changes the working directory first. |

`dev new` and `dev metalint` also take the target directory as their first positional argument, which is not the same as `--dir`: `dev metalint ./project` lints `./project`, while `dev metalint --dir ./project` changes into `./project` first.

`dev help` lists all commands.

### Other package scripts

| Script                 | Purpose                          |
| ---------------------- | -------------------------------- |
| `node --run dev`       | Run the dev server in watch mode |
| `node --run start`     | Run the dev server               |
| `node --run lint`      | Lint this repository             |
| `node --run format`    | Format this repository           |
| `node --run typecheck` | Run `tsc` type checking          |

---

## Commands

### `dev new [dir] [ecosystem] [templateName] [projectName]`

Creates a new project from a template.

1. If `dir` is missing, it asks for a directory. It offers to create the directory if it doesn't exist.
2. If `ecosystem` is missing, it asks you to pick one. Only ecosystems that have templates are listed.
3. If `templateName` is missing, it asks you to pick a template for that ecosystem.
4. If `projectName` is missing, it asks for one.
5. It copies `config/templates/<ecosystem>/<ecosystem>-<template>/` into the target directory, rendering every file with [Handlebars](https://handlebarsjs.com). It skips `node_modules` and `__pycache__`.

Options:

- `--force`: use the directory even if it isn't empty. Without it, the directory must be empty.
- `--options`: a comma-separated list of extra template options.

Templates you can pick from `dev new`:

| Ecosystem | Templates                                  |
| --------- | ------------------------------------------ |
| `nodejs`  | `hello-world`, `cli`, `web-server-express` |
| `deno`    | `webframework`                             |
| `cpp`     | `cmake`, `hello-world`, `playground`       |
| `rust`    | `hello-world`, `cli`, `gui`                |
| `go`      | `hello-world`, `cli`, `web-server`         |

`config/templates/` also contains template directories for `c`, `html`, `java`, `php`, `python` and `webext`. Not every template listed above has a directory yet.

### `dev license`

First asks whether you want a **software license**, **content license**, **data license**, or **font license**, then offers the licenses in that category:

- **Software:** first asks you to choose Public domain, Permissive, Weak copyleft, or Strong copyleft, then offers the licenses in that category (listed below).
- **Content:** CC0-1.0; the six Creative Commons 4.0 International licenses (CC-BY-4.0, CC-BY-SA-4.0, CC-BY-ND-4.0, CC-BY-NC-4.0, CC-BY-NC-SA-4.0, and CC-BY-NC-ND-4.0); and GFDL-1.3.
- **Data:** the Open Data Commons licenses PDDL-1.0, ODC-By-1.0, and ODbL-1.0, with notes in the license table.
- **Font:** SIL Open Font License 1.1 (`OFL-1.1`), GNU GPL v2.0 with Font exception (`GPL-2.0-with-font-exception`), and IPA Font License (`IPA`).

| Software category | Licenses                                                        |
| ----------------- | --------------------------------------------------------------- |
| Public domain     | Unlicense, CC0-1.0, 0BSD, MIT-0                                 |
| Permissive        | ISC, MIT, BSD-2-Clause, BSD-3-Clause, Zlib, Apache-2.0, BSL-1.0 |
| Weak copyleft     | MPL-2.0, EPL-2.0, LGPL-2.1-only, LGPL-3.0-only                  |
| Strong copyleft   | GPL-2.0-only, GPL-3.0-only, AGPL-3.0-only                       |

The final license chooser uses a regular Clack select when no licenses have notes. If any license has a non-empty note, it uses a table with **Name** and **Note** columns. Use ↑/↓ to move between licenses and Enter to choose one. Long names and notes wrap inside their columns, and the table scrolls to keep the highlighted license visible.

License names in both views are terminal hyperlinks to their SPDX license text pages. Open them with your terminal's link-opening shortcut, usually Ctrl+click or Cmd+click, in a terminal that supports hyperlinks.

Each option in [`utilities/license.ts`](../utilities/license.ts) supports an optional `note: 'Your explanation here'`. License notes appear in the **Note** column; notes on license types and software categories appear beside the option. Both choosers start on the first option. Stars (★) in labels are displayed as part of the name.

Writes the selected SPDX license text to `LICENSE` in the current directory (or the directory selected with `--dir`). An existing `LICENSE` file is replaced. Cancelling any prompt exits with code 1 without writing a file. The metalint license fix uses the same chooser.

### `dev metalint [dir] [--yes] [--strict]`

Checks the current project (or `dir`) against a set of **lint rules**. For each problem it finds, it offers to fix it.

| Option      | Description                                                       |
| ----------- | ----------------------------------------------------------------- |
| `--yes`     | Apply every fix without asking                                    |
| `--strict`  | Also run checks marked as _strict_. These are skipped by default. |
| `--match`   | Parsed but has no effect yet.                                     |
| `--only`    | Parsed but has no effect yet.                                     |
| `--exclude` | Parsed but has no effect yet.                                     |

What `dev metalint` does:

1. **Finds the project type**:
   - `only-directory`: there is no `.git`.
   - `with-vcs`: there is a `.git`, but the current branch has no remote.
   - `with-remotevcs`: there is a remote. The owner and name are read from the remote URL.
2. **Uses the config loaded at startup**, merging `config/dev-global.toml` with the target project's `dev.toml` (see below).
3. **Updates editor settings**:
   - If `.vscode/settings.json` exists, it sets `window.title` to your default title with the ecosystem name added, then merges in `config/vscode-config.jsonc`.
   - If `.zed/settings.json` exists, it merges in `config/zed-config.jsonc`.
4. **Collects rule files** from `config/metalint-rules/`:
   - `100-dir/*`: always.
   - `200-vcs/*`: if the project uses git.
   - `300-remotevcs/*`: if the project has a remote.
   - `400-ecosystem/_/*`: always.
   - `400-ecosystem/<ecosystem>/*`: for each detected ecosystem.
   - `500-name/_/<name>/*`, `500-name/<owner>/_/*`, and `500-name/<owner>/<name>/*`: if the project has a remote, in that order.

   For each rule filename, ignoring the leading numeric prefix, only the last collected rule runs.

5. **Runs each rule file** and prints `PASS`, `SKIP`, `FAIL` or `QUES` (a problem was found and it asks whether to fix it). A problem with no fix function counts as `FAIL`. Any `FAIL` makes the command exit with code 1.

For projects with a remote, metalint runs `zizmor --no-progress --strict-collection .` in the project root to audit local GitHub Actions files. Install `zizmor` on your `PATH`. Projects with no inputs are skipped; findings and tool errors count as `FAIL` and include zizmor's diagnostics. The check does not change files. Set `'remotevcs/zizmor/must-pass' = "off"` under `[rules]` to ignore failures from this check.

For Node.js projects with `"private": false` in `package.json`, metalint offers to create or update `.github/workflows/publish.yaml` from [`config/gh-actions-publish.yaml`](../config/gh-actions-publish.yaml).

### `dev lint [linter]`

Lints the project with the configured linters.

With no `linter`, it detects the project's files, then asks which linter(s) to run. Pass a linter name to run it directly:

```sh
dev lint yamllint
```

Right now there is one linter:

| Linter     | Files              | Command                                     |
| ---------- | ------------------ | ------------------------------------------- |
| `yamllint` | Detected as `yaml` | `yamllint -c <dev's config/.yamllint.yaml>` |

The files are detected once, before any linter runs, and their absolute paths replace `{files}` in the command. Everything on disk counts, including files and directories excluded by `.gitignore` and symlinked files; only `node_modules/` and `.data/` (and `.git/`, `target/`) are skipped. A linter with no matching files prints `SKIP`. A non-zero exit code from a linter makes `dev lint` exit with code 1.

Linter commands are defined under `[linters.<name>]` in [`config/dev-global.toml`](../config/dev-global.toml), with project overrides in `dev.toml`.

### `dev format [formatter]`

Formats the project with the configured formatters.

With no `formatter`, it lists every detected filetype with its file count and configured formatter. Types such as `binary`, `plaintext`, and `_other` appear even when their formatter is `none`. Configured types are selected initially; use the keyboard to choose what to run or change a formatter:

| Key          | Action                                                            |
| ------------ | ----------------------------------------------------------------- |
| ↑ / ↓        | Move between filetypes                                            |
| Space        | Toggle the highlighted type for this run                          |
| `a`          | Select or deselect all types with a configured formatter          |
| `p`          | Save a formatter for this type in the project's `dev.toml`        |
| `g`          | Save a global formatter for this type in `config/dev-global.toml` |
| `f`          | Show all file paths for the highlighted type                      |
| Enter        | Run the selected, configured formatters                           |
| Esc / Ctrl+C | Cancel                                                            |

Navigation stops at the first and last rows in both the filetype picker and file view. The file view scrolls with ↑ / ↓. Enter or Esc returns to the filetype picker; Ctrl+C cancels formatting.

The formatter menu includes **None**. Project settings take precedence over global settings; choose **Use global default** in the project menu to remove an override. Changes are saved immediately, and cancelling formatting does not undo saved settings.

Pass a formatter name to run it directly on all of its supported filetypes, overriding assignments and disabled filetypes:

```sh
dev format yamlfmt
```

Shared defaults come from [`config/dev-global.toml`](../config/dev-global.toml), with project overrides in `dev.toml`. A missing assignment or `false` means no formatter. Each selected filetype uses one formatter, and files assigned to the same formatter are grouped into one invocation. Config shape is validated using Ajv and an inline schema in [`utilities/util.ts`](../utilities/util.ts); configured formatters must support their assigned filetypes. The picker requires an interactive terminal; scripts can use `dev format <formatter>`.

Available formatters:

| Formatter           | Detected filetypes                                                             | Command                                      |
| ------------------- | ------------------------------------------------------------------------------ | -------------------------------------------- |
| `yamlfmt`           | `yaml`                                                                         | `yamlfmt -conf <dev's config/.yamlfmt.yaml>` |
| `prettier`          | `javascript`, `typescript`, `json`, `jsonc`, `css`, `html`, `markdown`, `yaml` | `prettier --write`                           |
| `rustfmt`           | `rust`                                                                         | `rustfmt`                                    |
| `biome`             | `javascript`, `typescript`, `json`, `jsonc`, `css`                             | `biome format --write`                       |
| `dprint`            | `javascript`, `typescript`, `json`, `jsonc`, `markdown`, `toml`                | `dprint fmt`                                 |
| `clang-format`      | `c`, `cpp`                                                                     | `clang-format -i`                            |
| `gofmt`             | `go`                                                                           | `gofmt -w`                                   |
| `zig`               | `zig` (`.zig`, `.zon`)                                                         | `zig fmt`                                    |
| `shfmt`             | `shell`                                                                        | `shfmt -w`                                   |
| `taplo`             | `toml`                                                                         | `taplo fmt`                                  |
| `perltidy`          | `perl`                                                                         | `perltidy -b -bext=/`                        |
| `rubyfmt`           | `ruby`                                                                         | `rubyfmt -i`                                 |
| `latexindent`       | `latex`                                                                        | `latexindent -w`                             |
| `markdownlint-cli2` | `markdown`                                                                     | `markdownlint-cli2 --fix`                    |
| `mdformat`          | `markdown`                                                                     | `mdformat`                                   |
| `gersemi`           | `cmake` (`CMakeLists.txt`, `.cmake`)                                           | `gersemi --in-place`                         |
| `ruff`              | `python`                                                                       | `ruff format`                                |

The formatter executables must be installed and available on `PATH`. dprint also needs a project configuration with plugins for the filetypes you want to format. Tools use their own project configuration by default, except for the shared `yamlfmt` config shown above. `latexindent -w` also creates backup and log files.

The files are detected once, before any formatter runs, and their absolute paths replace `{files}` in the command. Everything on disk counts, including files and directories excluded by `.gitignore` and symlinked files; only `node_modules/` and `.data/` (and `.git/`, `target/`) are skipped. A formatter with no matching files prints `SKIP`.

Formatter assignments and tool definitions can be overridden in `dev.toml` (see [`[format]`](#format) and [tool definitions](#formattersname-and-lintersname)). A tool receives the matching files from all its filetypes in one invocation, with duplicate paths removed.

### `dev version [--bump <patch|major|minor>] [--force] [--no-verify]`

Bumps the project's version, then creates a release commit and tag.

1. Stops if the git working tree has uncommitted changes. Pass `--force` to continue anyway.
2. Uses the newest `v*` tag as the current version, or `0.0.0` if there are no version tags.
3. With `--bump` or `-b`, applies the selected bump without prompting. Otherwise, it lists every file with a version to update and asks for the new version. Press `Alt+h`/`Alt+l` or the left and right arrow keys to switch between patch, minor, major, and a custom semver. Press `Esc` or `q` to quit. The list shows each file's current and final version as you switch or type. If a version tag exists, it warns below the file list when manifest versions differ from that tag and highlights those versions in yellow. A custom version must be higher than the current one.
4. Writes the new version into the version files of every ecosystem detected at the root (see the table below).
5. Does the same for every directory listed in `updateVersionDirectories` in `dev.toml`.
6. Runs `git add` on the changed files, commits with message `vX.Y.Z` (an empty commit if nothing changed), and creates an annotated tag `vX.Y.Z`. Pass `--no-verify` to forward it to `git commit` and skip its pre-commit and commit-msg hooks.
7. Shows the push command (`git push && git push --tags`) but doesn't run it.

It only changes versions that are already written in a file. If a file has no version field, or the version isn't a literal value, the file is left as it is. TOML files are edited with `utilities/mergetoml.py`, which keeps comments and formatting.

### `dev repos <subcommand>`

Manages repositories across GitHub accounts and organizations. Requires the private config described below.

| Subcommand                   | Description                                   |
| ---------------------------- | --------------------------------------------- |
| `fetch-repository-data`      | Fetches the list of repositories from GitHub. |
| `tui`                        | Opens a repository interactively.             |
| `sync`                       | Synchronizes the managed repositories.        |
| `run -- <command> [args...]` | Runs a command in every managed repository.   |

`dev repos run` forwards everything after `--` to it verbatim, so `dev repos run -- npm test --watch` runs `npm test --watch` in each repository.

### `dev changelog pull`

Pulls changelog information for the current git repository using the GitHub API.

### `dev changelog validate [--diff]`

Checks that `CHANGELOG.md` matches the changelog generated from the repository's GitHub releases.

It generates the changelog exactly like `dev changelog pull` does, then compares it with the `CHANGELOG.md` file. The exit code is:

- `0` if they match.
- `1` if they differ, or if the check could not be performed (not a git repository, no `CHANGELOG.md` file, GitHub API error).

Pass `--diff` to also print a unified diff between the current `CHANGELOG.md` and the generated one. Removed lines are red and added lines are green.

### `dev task <task>`

Runs a maintenance task across your repositories:

- `check-license-headers`
- `symlink-hidden-dirs`
- `validate-hyperupcall-archives`
- `create-vscode-launchers`
- `toggle-tools`

### `dev start-dev-server`

Starts the local web dashboard in `devserver/`, built with Hono. It listens on `PORT`, or `3000` if `PORT` isn't set. Pages include the project manager, workspaces, services, blocklists, dictionary, and open file/directory.

### `dev call get-ecosystems [directory]`

Prints the IDs of the ecosystems detected in a directory, one per line.

---

## Ecosystems

Code: `utilities/ecosystems.ts`. An ecosystem defines four things: how to detect it, which lint rule files apply to it, how to update its version, and (optionally) its templates. A project can match more than one ecosystem.

| ID                 | Detected when                                          | Version updated in                                                                                              |
| ------------------ | ------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------- |
| `nodejs`           | `package.json` exists                                  | `package.json`                                                                                                  |
| `vscode-extension` | `package.json` has a `displayName` field               | `package.json`                                                                                                  |
| `deno`             | `deno.json` or `deno.jsonc` exists                     | `deno.json` / `deno.jsonc`                                                                                      |
| `c`                | `*.c` files exist, or `CMakeLists.txt` declares `C`    | First matching file: `CMakeLists.txt`, `configure.ac`/`.in`, `meson.build`, `GNUmakefile`/`Makefile`/`makefile` |
| `cpp`              | `CMakeLists.txt` declares `CXX`                        | Same as `c`                                                                                                     |
| `python`           | `pyproject.toml` or top-level `*.py` files exist       | `pyproject.toml`, `setup.cfg` or `setup.py`                                                                     |
| `bash`             | `basalt.toml` exists                                   | `basalt.toml` (`[package].version`)                                                                             |
| `woof-plugin`      | `manifest.ini` and `tools` both exist                  | `manifest.ini`                                                                                                  |
| `zed-extension`    | `extension.toml` exists                                | `extension.toml` (top-level `version`)                                                                          |
| `java`             | `gradlew`, `build.gradle` or `build.gradle.kts` exists | `gradle.properties`, `build.gradle{,.kts}`, `pom.xml`                                                           |
| `rust`             | `Cargo.toml` exists                                    | `Cargo.toml` (`[package].version`), plus the root package's entry in `Cargo.lock`                               |
| `webext`           | `manifest.json` has a `manifest_version` key           | `manifest.json`                                                                                                 |
| `go`               | `go.mod` or `*.go` files exist                         | `VERSION` file, if it exists (Go module versions come from git tags)                                            |

---

## The `dev.toml` file

`dev.toml` is an **optional, per-project** config file. It goes in the project's **root directory**, which is the directory `dev` runs in, set by `--dir` or by the positional `dir` argument of `dev metalint`.

- The file is parsed as TOML with [`smol-toml`](https://github.com/squirrelchat/smol-toml).
- Before running a command, [`loadConfig`](../utilities/util.ts) loads `config/dev-global.toml` in the dev repository and the project's `dev.toml`, after applying `--dir`. For `dev metalint`, the positional target directory selects the project config.
- Missing files contribute an empty object. Project tables override individual global keys, including `false` values; project arrays such as `updateVersionDirectories` replace global arrays, including when empty.
- Both files are validated before merging. The merged config must include the identity fields, complete manifest defaults, and formatter/linter tables; merged tool definitions must include both `filetypes` and `run`. Invalid TOML or schema errors stop the command and identify the file or merged configuration. The resolved object is passed to **`dev new`**, **`dev metalint`**, **`dev version`**, **`dev format`**, and **`dev lint`**.
- The shared parser, `loadConfigFile(filepath, validate = false)` in [`utilities/util.ts`](../utilities/util.ts), can also parse a file without schema validation. Startup loading enables validation.
- The name must be `dev.toml`. The `directory/no-files` lint rule reports the old name `project.toml` and offers to rename it to `dev.toml`.

### Schema

The type is `Config` in `types.d.ts`:

```ts
type Config = {
	fullname: string
	public_email: string
	website: string
	manifest: {
		package_json_author: string
		package_json_publisher: string
		funding_yml_github: string
	}
	formatters: Record<string, { filetypes: string[]; run: string[] }>
	linters: Record<string, { filetypes: string[]; run: string[] }>
	rules?: Record<string, 'off'>
	updateVersionDirectories?: string[]
	format?: {
		filetypes?: Record<string, string | false>
	}
}
```

This is the complete config returned by `loadConfig`, which always validates the merged result. `loadConfigFile` returns a `ConfigFile` containing partial overrides, so project files can omit values supplied by `config/dev-global.toml`. Unknown top-level keys are ignored by commands.

### `fullname`, `public_email`, and `website`

Public identity defaults are set at the top level of `config/dev-global.toml`. Projects can override individual values in `dev.toml`.

```toml
fullname = "Your Name"
public_email = "you@example.com"
website = "https://example.com"
```

Put these keys before any `[table]` header. `dev new` templates receive `{{fullname}}`, `{{public_email}}`, `{{website}}`, and the resolved `manifest` object. `{{Fullname}}` remains available for existing templates.

### `[manifest]`

Shared defaults for generated metadata:

```toml
[manifest]
package_json_author = "{fullname} <{public_email}> ({website})"
package_json_publisher = "your-publisher"
funding_yml_github = "your-github-account"
```

- `package_json_author` is the author enforced by metalint for public Node.js packages with a remote repository. Private packages and projects without a remote still have the author removed.
- `package_json_publisher` is the VS Code publisher used in extension IDs by `dev task create-vscode-launchers`.
- `funding_yml_github` is the GitHub account written by the funding rule to `FUNDING.yml`.

Manifest strings support `{fullname}`, `{public_email}`, and `{website}`. `loadConfig` expands them after merging global and project config, so overriding an identity field also updates inherited templates. Unknown variables are errors; required values are checked during config loading. `loadConfigFile` returns raw templates so saving formatter assignments preserves the placeholders. Individual metalint rules receive the resolved config alongside `project`.

### `[rules]`

Used by `dev metalint`. Turns off individual lint checks.

```toml
[rules]
'version-control/project-name/local-remote-name-mismatch' = "off"
'remote-url/license/must-have-license-file' = "off"
```

- **Keys** are rule IDs in the form `<category>/<rule-name>/<issue-id>` (see below). Quote them, because they contain `/`.
- **Values**: `"off"`. A turned-off check prints `SKIP`, and the next check runs. Other values fail schema validation.
- Global rules override the built-in defaults, and project rules override global rules. The only built-in default: for `awesome-lists/awesome-bash`, `remote-url/remote-metadata/disable-projects-tab` and `remote-url/remote-metadata/default-branch-main` are off.

#### How rule IDs are built

For a rule file at `config/metalint-rules/<…>/<parent-dir>/<NN-file>.ts` that reports an issue with `id: '<issue-id>'`:

```
<parent-dir>/<file>/<issue-id>
```

All `NN-` numeric prefixes are removed. Examples:

| Rule file                           | Issue ID                     | `dev.toml` key                                            |
| ----------------------------------- | ---------------------------- | --------------------------------------------------------- |
| `200-vcs/10-project-name.ts`        | `local-remote-name-mismatch` | `version-control/project-name/local-remote-name-mismatch` |
| `300-remotevcs/30-license.ts`       | `must-have-license-file`     | `remote-url/license/must-have-license-file`               |
| `400-ecosystem/woof-plugin/woof.ts` | `name-mismatch`              | `woof-plugin/woof/name-mismatch`                          |

Only the **direct parent directory** is part of the ID. For example, rules in `400-ecosystem/_/` get IDs starting with `_/`, and `500-name/_/.github/readme.ts` gets IDs starting with `.github/readme`.

Every issue has a required `id`, so every lint check can be turned off from `dev.toml`.

#### Examples of rule IDs you can turn off

| Key                                                                 | What it checks                                          |
| ------------------------------------------------------------------- | ------------------------------------------------------- |
| `version-control/project-name/local-remote-name-mismatch`           | Local directory name matches the remote repository name |
| `version-control/readme/must-exist`                                 | Exactly one readme file exists                          |
| `version-control/readme/must-be-uppercase`                          | Readme file name is uppercase (`README.md`)             |
| `version-control/readme/must-have-matching-title`                   | Readme title matches the expected title                 |
| `version-control/readme/must-have-title-that-includes-project-name` | Readme title includes the project name                  |
| `remote-url/remote-metadata/disable-projects-tab`                   | GitHub "Projects" tab is turned off                     |
| `remote-url/remote-metadata/default-branch-main`                    | Default branch is `main`                                |
| `remote-url/license/must-have-license-file`                         | A license file exists                                   |
| `remote-url/license/must-have-correct-contents`                     | License file has the expected contents                  |
| `woof-plugin/woof/name-mismatch`                                    | Woof plugin name is consistent                          |
| `woof-plugin/woof/description-mismatch`                             | Woof plugin description is consistent                   |

To find more IDs, search `config/metalint-rules/` for `id:`.

### `updateVersionDirectories`

Used by `dev version`. A list of **subdirectories, relative to the project root**, whose version files are updated along with the root's.

```toml
updateVersionDirectories = ["packages/cli", "editors/vscode"]
```

`dev version` runs ecosystem detection separately in each listed directory. It updates the version files of whatever ecosystems it finds there and adds those files to the release commit.

Use this in monorepos, or when a project bundles a package from a different ecosystem. For example, a Rust tool with a VS Code extension in `editors/vscode/`.

- Put this key at the top level of the file, **before** any `[table]` header. TOML puts keys written after a header inside that table.
- If a listed directory matches no ecosystem, nothing in it changes.
- If the key is missing, only the project root is updated.

### `[format]`

Used by `dev format`. The tables in `config/dev-global.toml` provide shared defaults, and the same tables in a project's `dev.toml` override individual keys.

`[format.filetypes]` assigns a formatter to each detected filetype. Use `false` to disable formatting for a type:

```toml
[format.filetypes]
typescript = "biome"
markdown = "mdformat"
toml = false
```

Keys are filetype IDs from `utilities/filetype.ts`, such as `typescript`, `python`, and `cmake`. They are not extensions: `.ts` and `.tsx` both use `typescript`. Values must name a registered formatter that supports that filetype, or be `false`.

### `[formatters.<name>]` and `[linters.<name>]`

Define tools in `config/dev-global.toml` or a project's `dev.toml`. Each tool has a non-empty `filetypes` array and a non-empty `run` array containing the executable followed by its arguments. Project definitions override individual fields; arrays replace the global array in full. New tools must supply both fields after merging.

```toml
[formatters.prettier]
run = ["prettier", "--config", "{root_dir}/.prettierrc.json", "--write", "{files}"]

[linters.yamllint]
filetypes = ["yaml"]
run = ["yamllint", "-c", "{dev_dir}/config/.yamllint.yaml", "{files}"]
```

Variables are expanded in `run` when the tool executes:

| Variable     | Value                                                                 |
| ------------ | --------------------------------------------------------------------- |
| `{dev_dir}`  | Absolute path to the dev repository                                   |
| `{root_dir}` | Absolute path to the target project directory, after applying `--dir` |
| `{files}`    | Matching absolute file paths, each passed as a separate argument      |

`{dev_dir}` and `{root_dir}` can appear anywhere in an argument, including the executable. `{files}` must occupy an entire argument after the executable and can appear anywhere among the arguments. File paths are inserted literally, so spaces and braces in filenames are preserved. Commands run in the project directory without shell interpretation. Files are only passed where `{files}` appears; omit it for tools that discover their own inputs. Tools with no matching files are skipped.

### Full example

```toml
# Top-level keys must come before any [table].
updateVersionDirectories = ["editors/vscode"]

[rules]
'version-control/project-name/local-remote-name-mismatch' = "off"
'remote-url/remote-metadata/default-branch-main' = "off"

[format.filetypes]
typescript = "biome"
toml = false
```

---

## Private global config (`dev.config.js`)

This is separate from `dev.toml`. Commands that work across many repositories (`repos`, `task`, and the dev server) read a private, machine-wide config:

- Path: `~/.devhidden/configs/dev.config.js`, or the path in the `DEV_CONFIG` environment variable.
- It must be an ES module with `export default { ... }`.
- Any string that starts with `~/` is expanded to an absolute path.
- Required keys: `paths` (object), `pinnedProjects` (array), `knowledgeFolders` (array of `{ id, name, path }`), `binaries` (object with `obsidian` and `clion` command arrays).
- Print one resolved value: `node utilities/print-dev-config.mjs paths.nodeBinary`.

The full type is `DevConfig` in `utilities/dev-config.ts`. `paths.hiddenDirsRepositoryDir` is optional: `dev task symlink-hidden-dirs` defaults it to a `hidden-dirs` directory next to `paths.managedRepositories`.

### Environment variables

The CLI and dev server load the repository's `.env` with Node's built-in `loadEnvFile()`, regardless of the current directory. The file is optional, and existing environment variables take precedence.

| Variable            | Purpose                                                   |
| ------------------- | --------------------------------------------------------- |
| `GITHUB_AUTH_TOKEN` | GitHub token, usually set in `.env` (see `.env.example`). |
| `DEV_CONFIG`        | Another path for the private config                       |
| `PORT`              | Dev server port (default `3000`)                          |

---

## Adding to the tool

### Writing a lint rule

Create a `.ts` file under the right `config/metalint-rules/` category. It must export `issues`, an async generator of type `Issues`:

```ts
import type { Issues } from '#types'

export const issues: Issues = async function* issues({ project }) {
	yield {
		id: 'some-check', // required; used to identify the rule when troubleshooting and in the config file
		message: ['What is wrong', 'Why'],
		fix: async () => {
			/* ... */
		}, // optional; without it the check counts as FAIL
		strict: false, // if true, it only runs with --strict
		// skip: 'reason',           // yield this to skip the rest of the file
	}
}
```

Export `skip` from the module to turn off the whole file. To have a file replace a more general one, give it the same base name in a more specific directory.

### Adding an ecosystem

Add an entry to `ecosystems` in `utilities/ecosystems.ts` with `label`, `ecosystemInDir`, `lintFileGlobs` and `updateVersion`. You can also add `templates` and `vscodePackId`. If you add templates, put them in `config/templates/<id>/<id>-<template>/`.

---

## Repository layout

| Path                     | Contents                                                                                                                 |
| ------------------------ | ------------------------------------------------------------------------------------------------------------------------ |
| `cli/dev.ts`             | CLI entry point and command definitions                                                                                  |
| `commands/`              | Code for each command                                                                                                    |
| `utilities/`             | Ecosystem definitions, filetype detection, private config loader, TOML merge helper (`mergetoml.py`), repository helpers |
| `config/metalint-rules/` | Lint rule files, grouped by category                                                                                     |
| `config/templates/`      | Project templates for `dev new`                                                                                          |
| `config/*`               | Shared config files that rules copy into projects (EditorConfig, clang-format, yamllint, …)                              |
| `devserver/`             | Web dashboard (Hono)                                                                                                     |
| `types.d.ts`             | Shared types, including `Config` (the `dev.toml` schema)                                                                 |
| `dev.toml`               | This repository's own `dev.toml`                                                                                         |
