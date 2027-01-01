# Orbit 🪐
![CI](https://github.com/VallabhPatil3078/orbit/actions/workflows/ci.yml/badge.svg)
[![Website](https://img.shields.io/badge/Website-orbit-blue?style=flat&logo=google-earth)](https://vallabhpatil3078.github.io/orbit/)

**Orbit** is a localized, DAG-based task orchestrator that checks your Git commits before they are made.

By intercepting Git hooks (like pre-commit), Orbit intelligently schedules validation checks—such as formatters, linters, and unit tests. Instead of naive parallel execution, Orbit parses task configurations into a Directed Acyclic Graph (DAG), executing independent tasks concurrently while strictly enforcing execution order for dependent tasks.

<div align="center">
  <br>
  <img src="docs/assets/architecture.svg" alt="Orbit Architecture">
  <br>
</div>

## Features
- **Checks what you commit:** tasks can run on a copy of exactly the staged content, so unstaged edits neither hide a problem nor cause one. Your files are never stashed or modified.
- **Parallel by dependency:** independent tasks run at the same time; dependent tasks wait for each other.
- **Path filtering:** skips tasks whose files have not changed. Orbit does not cache task results.
- **File lists:** commands can ask for just the files that changed.
- **Clear output:** live, labelled task output with durations, and the reason for every failure.
- **Reliable timeouts:** a task that overruns is stopped along with its child processes.
- **Single binary:** nothing to add to your project besides `orbit.yaml`.

## System Architecture
Orbit decouples parsing, graph math, and process execution into clean packages:

<br>
<div align="center">
  <img src="docs/assets/package-structure.svg" alt="Package Structure">
</div>
<br>

## Quick start

Install Orbit with Go 1.26 or later:

```bash
go install github.com/VallabhPatil3078/orbit@latest
```

or download a binary from the [releases page](https://github.com/VallabhPatil3078/orbit/releases) and put it on your `PATH`. Then, in your repository:

```bash
orbit init      # create orbit.yaml and install the pre-commit hook
orbit validate  # check orbit.yaml after editing it
orbit run       # try it without committing
```

New configurations check **staged** content, so `git add` your changes first. Orbit tells you if it leaves out unstaged edits; `orbit run --against working_tree` checks the files on disk.

After cloning a repository that already has an `orbit.yaml`, run `orbit init` once to install the hook. Git does not install hooks by itself.

A local hook is a convenience, not an enforcement: anyone can bypass it with `git commit --no-verify`. Run Orbit [in CI](#continuous-integration) as well.

## Configuration

Orbit uses the nearest `orbit.yaml`, looking from the current directory up to the top of the repository.

```yaml
version: 1
run_against: staged
link_paths: ["node_modules"]

tasks:
  lint:
    command: "npx eslint ."
    trigger_paths: ["**/*.js", "**/*.ts"]
  format:
    command: "npx prettier --check ."
    ignore_paths: ["docs/**"]
  build:
    command: "npm run build"
    depends_on: ["lint", "format"]
    timeout: "5m"
```

| Key | Meaning |
|---|---|
| `version` | Schema version. Defaults to `1`. |
| `run_against` | `staged` or `working_tree` (the default). See [below](#checking-staged-content). |
| `link_paths` | Untracked paths, relative to the top of the repository, that tasks need in `staged` mode. |
| `tasks.<name>.command` | Command line, run by `sh -c`, or by `cmd` on Windows. Required. |
| `tasks.<name>.depends_on` | Tasks that must succeed first. |
| `tasks.<name>.working_dir` | Where to run, relative to `orbit.yaml`. |
| `tasks.<name>.trigger_paths` | Run only if a changed file matches one of these globs. |
| `tasks.<name>.ignore_paths` | Changed files to disregard. Takes precedence over `trigger_paths`. |
| `tasks.<name>.timeout` | Time limit, such as `90s` or `5m`. Defaults to `10m`. |

Globs support `**` and are relative to the top of the repository. A task without filters runs unless everything it depends on is skipped. If nothing is staged, all tasks run.

Top-level keys that start with `x-` are ignored, which leaves room for YAML anchors. Any other unknown key fails `orbit validate`, while `orbit run` only warns, except where a misspelling could weaken the check.

### Checking staged content

By default, tasks see the files on disk. That can differ from what you commit: a fix you forgot to stage makes the check pass, and the commit is still broken. Orbit warns when it notices this.

With `run_against: staged`, tasks run in a temporary copy of the staged content instead. `orbit init` sets this for new projects. To override it for one run, use `--against staged` or `--against working_tree`.

Things to know about this mode:

- **Untracked files are absent.** List what tasks need, such as `node_modules` or `.venv`, in `link_paths`. `orbit init` adds the ones it finds. These are links: a task that writes to one changes the original. On Windows, directories work for everyone, but linking a single file needs Developer Mode or administrator rights.
- **Fixers have no effect,** because they change the copy. Use check modes such as `prettier --check`, or run fixers with `working_tree`.
- **Workspaces and editable installs** can lead from a linked dependency back to files on disk. Orbit warns about the common cases if those files have unstaged changes.
- **It is not a git repository.** Tasks that need the real one can find it in `ORBIT_REPO_ROOT`. Submodule directories are empty, and paths that lead out of the repository do not work.
- **Large repositories take longer.** Orbit copies every tracked file, but only when at least one task will run.
- **Go recompiles more,** because the path changes each time. `go test -trimpath` avoids that.

### Passing changed files to a command

Each task can read the list of changed files that match its filters:

| Variable | Content |
|---|---|
| `ORBIT_FILES0` | Path to a list separated by NUL characters. Safe for any file name. |
| `ORBIT_FILES` | Path to a list with one file per line. |
| `ORBIT_REPO_ROOT` | Top of the real working tree. |

```yaml
tasks:
  lint:
    command: 'xargs -0 npx eslint --no-warn-ignored < "$ORBIT_FILES0"'
    trigger_paths: ["**/*.js"]
```

On Windows, commands run in `cmd`, which writes variables as `%ORBIT_FILES%` and has no `xargs`. PowerShell can read the list:

```yaml
tasks:
  lint:
    command: 'powershell -NoProfile -Command "$f = Get-Content -Encoding utf8 $env:ORBIT_FILES; if ($f) { npx eslint --no-warn-ignored $f; exit $LASTEXITCODE }"'
    trigger_paths: ["**/*.js"]
```

Paths are absolute. Deleted files are left out, so the list can be empty. With `--all`, named tasks, or nothing staged, it holds every tracked file that matches.

Behind the scenes, Orbit groups the tasks into dependent "Tiers" and processes them exactly like this:

<br>
<div align="center">
  <img src="docs/assets/execution.svg" alt="DAG Execution">
</div>
<br>

## Commands

| Command | Purpose |
|---|---|
| `orbit init` | Create `orbit.yaml` if there is none, and install the hook. `--force` replaces both and keeps backups. |
| `orbit run` | Run the tasks that the staged files call for. |
| `orbit run <task>...` | Run these tasks and what they depend on, whatever has changed. |
| `orbit validate` | Check `orbit.yaml` without running anything. |
| `orbit version` | Print the version. |

Options for `orbit run`:

| Option | Meaning |
|---|---|
| `--all` | Run every task, ignoring path filters. |
| `--base <ref>` | Choose tasks by the tracked files that changed since branching off `ref`. Checks the files on disk. |
| `--against <mode>` | Override `run_against`. |
| `-q`, `--quiet` | Print only failed tasks and the final status. |

## Exit codes

| Code | Meaning |
|---|---|
| `0` | Success |
| `1` | Invalid configuration or usage, such as an unknown task name on the command line, or Orbit could not do its work |
| `2` | Dependency error in `orbit.yaml`: a cycle, or `depends_on` names an unknown task |
| `3` | A task failed |
| `4` | A task timed out (takes priority over `3`) |
| `128 + n` | Stopped by signal `n`, for example `130` for Ctrl-C |

## Continuous integration

For pull requests, run the tasks that the changes call for. This GitHub Actions workflow fetches the full history, so that Orbit can find where the branch began:

```yaml
on: pull_request
permissions:
  contents: read
jobs:
  orbit:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
        with:
          fetch-depth: 0
      - uses: actions/setup-go@v7
        with:
          go-version: "1.26.x"
      - run: go install github.com/VallabhPatil3078/orbit@v0.2.0
      - run: orbit validate
      - run: orbit run --quiet --base "origin/$GITHUB_BASE_REF"
```

Add the steps that install your own tools before the last one. In builds that are not for a pull request there is no base to compare with, so run everything: `orbit run --quiet --all`.

## Verifying a download

Releases after v0.1.2 come with signed checksums, a software bill of materials for each archive, and build provenance. With the [GitHub CLI](https://cli.github.com):

```bash
gh attestation verify orbit_Linux_x86_64.tar.gz --repo VallabhPatil3078/orbit
```

Or with [cosign](https://docs.sigstore.dev/cosign/):

```bash
cosign verify-blob checksums.txt --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp '^https://github.com/VallabhPatil3078/orbit/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum --check --ignore-missing checksums.txt
```

On macOS, use `shasum -a 256 --check --ignore-missing checksums.txt` for the last step.

## Upgrading from 0.1

Existing `orbit.yaml` files keep working. After installing the new version, in each repository:

1. Run `orbit validate`. It now reports misspelled keys, which used to be ignored.
2. Run `orbit init` to update the hook. It keeps your `orbit.yaml`.
3. Consider adding `run_against: staged`, which is not turned on for existing configurations. Read [what it changes](#checking-staged-content) first.
4. If a script reads Orbit's output or exit codes, or a Windows command contains extra quoting, see "Changed" in the [changelog](CHANGELOG.md).

Update everyone who shares the repository: version 0.1 ignores `run_against` and `link_paths` without saying so.

## Troubleshooting

- **`orbit: not found on PATH`:** add Go's bin directory, usually `~/go/bin`, to your `PATH`. Graphical Git clients may not read your shell's settings.
- **"a pre-commit hook already exists":** add `orbit run || exit 1` to that hook, or replace it with `orbit init --force`.
- **"core.hooksPath is set":** your hooks are managed elsewhere, for example by Husky. Add `orbit run || exit 1` to the hook there.
- **A tool is "not found" only when committing:** add its directory to `link_paths`.
- **A task that runs `git` in another repository misbehaves:** with `working_tree`, tasks inherit variables that point git at the repository being committed to. Start the command with `unset $(git rev-parse --local-env-vars);`.
- **Skip the hook once:** `git commit --no-verify`.
- **Uninstall:** delete the hook, whose path is printed by `git rev-parse --git-path hooks/pre-commit`, and `orbit.yaml`.

## Compatibility
Within schema version 1, keys are only ever added; their meaning does not change without a new version. The command line and `orbit.yaml` are Orbit's public interface. The Go packages in this repository are not.

## Contributing
We welcome contributions! See [CONTRIBUTING.md](CONTRIBUTING.md). To report a vulnerability, see [SECURITY.md](SECURITY.md).

## License
Orbit is released under the [MIT License](LICENSE).
