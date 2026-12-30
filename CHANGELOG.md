# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.2.0] - 2026-12-30

See [Upgrading from 0.1](README.md#upgrading-from-01).

### Added
- `run_against: staged` checks a temporary copy of the staged content. New configurations use it; existing ones are unchanged. `--against` overrides it, and `link_paths` provides untracked dependencies.
- `orbit run <task>...` runs the named tasks and what they depend on.
- `ORBIT_FILES`, `ORBIT_FILES0` and `ORBIT_REPO_ROOT` are available to tasks.
- Task and total durations, the reason for each failure, and the tasks that were not run because of one.
- `orbit version`.
- `orbit.yaml` is found from any directory inside the repository.
- Warnings when the files on disk differ from what is being committed or checked.
- Live streaming of task output.

### Changed
- `orbit validate` fails on unknown keys and suggests corrections; `orbit run` warns.
- `orbit run` rejects invalid glob patterns with exit code 1. It used to skip the task.
- `orbit init` leaves a hook from another tool in place and exits with 1. It used to replace the hook, which then no longer ran. Use `--force` to replace it.
- `orbit init` exits with 1 whenever it did not install the hook.
- `orbit run <argument>` used to ignore the argument.
- `--base` compares with the point where the branch began, not with the tip of the other branch.
- Interrupted runs exit with 128 plus the signal number.
- Renamed files count as changed in both places.
- Errors and warnings go to stderr. The layout of other output has changed too.
- On Windows, commands reach `cmd` exactly as written. Remove any extra quoting added to work around this.

### Fixed
- A very long line of output no longer hangs a run.
- A task that exits with 0 after being stopped by a timeout or signal now counts as failed.
- A background process that keeps a task's output open is subject to the task's timeout.
- The end of a failed task's output is no longer lost, and output is no longer printed twice.
- Closing the terminal stops running tasks.
- `orbit init` installs the hook in fresh clones, linked worktrees and submodules, and makes the hook executable. With `--force` it backs up `orbit.yaml` too, and it never overwrites a backup.
- `orbit init` no longer discards a hook that runs Orbit alongside other commands.
- Files with non-ASCII names now match path filters.
- A `--base` value can no longer be interpreted as a git option.
- Repositories that use SHA-256 work before their first commit.
- A missing `working_dir` is reported as the reason for a failure.

### Security
- Releases include signed checksums, SBOMs and build provenance.

## [0.1.2] - 2026-09-20

### Fixed
- `orbit --version` reports the right version when installed with `go install`.

## [0.1.1] - 2026-09-20

### Changed
- The `orbit init` template explains more of the available options.

## [0.1.0] - 2026-09-18

First tagged release.

### Added
- Config Schema versioning (implicitly `version: 1`) to ensure forwards-compatibility.
- Per-task timeout configuration in `orbit.yaml`.
- OS-level process tree cleanup (Job Objects on Windows, Process Groups on Unix) for proper cancellation.
- Graceful shutdown sequence (`SIGTERM` -> 5s -> `SIGKILL`) on Unix platforms.
- `orbit --version`, set at build time.

### Changed
- Standardized exit codes (1: Config Error, 2: DAG Error, 3: Task Failure, 4: Timeout).
- Concurrent execution model now bounds all tasks with explicit context timeouts.
- Quiet mode (`--quiet`) for minimal CI logging.
- Module path renamed to `github.com/VallabhPatil3078/orbit`.

### Fixed
- Fixed cascade skip evaluation logic to correctly evaluate OR filters.
- Re-normalized line-endings to `LF` to fix cross-platform hash inconsistencies.
- Eliminated Windows CI flakes by removing `powershell` dependencies from tests.

[Unreleased]: https://github.com/VallabhPatil3078/orbit/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/VallabhPatil3078/orbit/compare/v0.1.2...v0.2.0
[0.1.2]: https://github.com/VallabhPatil3078/orbit/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/VallabhPatil3078/orbit/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/VallabhPatil3078/orbit/releases/tag/v0.1.0
