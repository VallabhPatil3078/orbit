# Contributing to Orbit

First off, thank you for considering contributing to Orbit! 

To keep the repository clean and maintainable, please follow these guidelines when contributing:

## Branching Strategy
- Do not push directly to `main`.
- Create a feature branch for your work: `git checkout -b feature/your-feature-name` or `git checkout -b fix/your-bug-fix`.

## Local Development & Testing
Orbit checks its own commits. After cloning, run `go install . && orbit init`; from then on `orbit.yaml` is applied to each commit. To run the checks yourself:

1. **Format your code**: `gofmt -w .`
2. **Run the tests**: `go test -race ./...`
3. **Run the linter**: `golangci-lint run` ([installation](https://golangci-lint.run/docs/welcome/install/))
4. **Add tests**: any new feature or bug fix must include tests that fail without it.

Orbit supports Linux, macOS and Windows. `GOOS=windows go vet ./...` finds most mistakes in code for another platform, and CI runs the tests on all three.

Tests that use git must call `testutil.IsolateGit` from `TestMain` and create repositories with `testutil.NewRepo`, so that they never touch a real one.

## Commit Messages
We follow [Conventional Commits](https://www.conventionalcommits.org/). Please format your commit messages clearly:
- `feat: added a new feature`
- `fix: resolved a bug`
- `docs: updated documentation`
- `chore: routine tasks`

## Pull Requests
- Provide a clear and descriptive title for your PR.
- Fill out the PR description with the problem you are solving and how you solved it.
- Ensure the CI workflow passes.
- Describe changes that users will notice under "Unreleased" in [CHANGELOG.md](CHANGELOG.md).

## Releasing
For maintainers:

1. Make sure CI is green on `main`, including macOS. The release workflow does not test macOS, because its runners are sometimes unavailable.
2. In `CHANGELOG.md`, move the entries under "Unreleased" to the new version. They become the release notes; without them the release stops. A pre-release may use the "Unreleased" entries.
3. Push a tag such as `v0.2.0`. The release workflow repeats the other checks, then builds, signs and publishes. A tag such as `v0.2.0-rc.1` creates a pre-release.
