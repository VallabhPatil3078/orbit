package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/VallabhPatil3078/orbit/pkg/config"
	"github.com/VallabhPatil3078/orbit/pkg/git"

	"github.com/spf13/cobra"
)

const configTemplate = `# Orbit configuration file — full docs: https://github.com/VallabhPatil3078/orbit#readme
version: 1

# Check exactly what is being committed, in a temporary copy, instead of the
# files on disk. Tasks that modify files need "working_tree" instead.
run_against: staged

# Untracked paths that tasks need, such as installed dependencies.
link_paths: []

tasks:
  # Tasks with no dependencies run first, in parallel.
  # Replace 'echo' with your real lint/test/build commands.
  lint:
    command: "echo Linting code..."
    depends_on: []
    # Only runs when a matching file has changed (supports ** globs).
    # Adjust to your stack, e.g. "**/*.go", "**/*.py", "src/**/*.ts"
    trigger_paths: ["src/**"]

  test:
    command: "echo Running tests..."
    # Waits for lint, but has its own trigger_paths, so it can run when lint
    # is skipped. Without any, it would be skipped whenever lint is.
    depends_on: ["lint"]
    working_dir: "."          # run from a subdirectory if needed, e.g. "backend"
    timeout: "2m"               # optional — overrides the global default
    trigger_paths: ["src/**", "test/**"]
    ignore_paths: ["**/*.md"]   # excluded from triggering, checked first

# Tip: run "orbit validate" any time to check this file without
# actually executing any tasks.
`

const hookScript = `#!/bin/sh
# Installed by "orbit init".
if ! command -v orbit >/dev/null 2>&1; then
  echo "orbit: not found on PATH, so this commit was blocked." >&2
  echo "Install it, or bypass the hook once with: git commit --no-verify" >&2
  exit 1
fi
exec orbit run
`

// generatedHooks are the scripts Orbit has ever installed. A hook identical to
// one of them holds nothing of the user's and can be replaced freely.
var generatedHooks = []string{hookScript, "#!/bin/sh\nexec orbit run\n"}

func newInitCmd() *cobra.Command {
	var force bool
	c := &cobra.Command{
		Use:   "init",
		Short: "Initializes Orbit in the current repository",
		Long: `Generates the orbit.yaml config file and installs the Git pre-commit hook.
An existing orbit.yaml is kept, so this is also how to install the hook after cloning.`,
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return initialize(force)
		},
	}
	c.Flags().BoolVarP(&force, "force", "f", false, "Replace an existing orbit.yaml and hook, keeping backups")
	return c
}

func initialize(force bool) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	repo, repoErr := git.Open(dir)
	if repoErr == nil {
		dir = repo.Root
	}

	template := configTemplate
	if repoErr == nil {
		// Without these, the first real lint or test would not find its tools.
		if deps, err := repo.DependencyDirs(); err == nil && len(deps) > 0 {
			quoted, err := json.Marshal(deps) // a JSON list is also a YAML one
			if err != nil {
				return err
			}
			template = strings.Replace(template, "link_paths: []", "link_paths: "+string(quoted), 1)
		}
	}
	if err := writeConfig(filepath.Join(dir, config.FileName), template, force); err != nil {
		return err
	}
	if repoErr != nil {
		return fmt.Errorf("the pre-commit hook was not installed: %w", repoErr)
	}
	if err := installHook(repo, force); err != nil {
		return err
	}
	fmt.Println("Orbit is ready! See the comments in orbit.yaml for a full feature walkthrough, or run 'orbit validate' to check your config.")
	return nil
}

func writeConfig(path, content string, force bool) error {
	_, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	case !force:
		fmt.Println("[V] Keeping the existing orbit.yaml (use --force to replace it)")
		return nil
	default:
		if err := backUp(path); err != nil {
			return err
		}
	}
	if err := replaceFile(path, content, 0o644); err != nil {
		return err
	}
	fmt.Println("[V] Created orbit.yaml")
	return nil
}

func installHook(repo *git.Repo, force bool) error {
	dir, custom, err := repo.HooksDir()
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "pre-commit")
	if custom {
		return fmt.Errorf(`the pre-commit hook was not installed: core.hooksPath is set to
  %s
which other repositories or tools may use. To run Orbit, add this line to %s:
  orbit run || exit 1`, dir, path)
	}

	info, err := os.Lstat(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err == nil {
		content, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("could not read the existing pre-commit hook: %w", err)
		}
		switch {
		case isGenerated(string(content)):
			// Written again below, which updates it and repairs its mode.
		case force:
			if err := backUp(path); err != nil {
				return err
			}
			warn("The previous pre-commit hook no longer runs.")
		case callsOrbit(string(content)):
			if resolved, err := os.Stat(path); err == nil {
				info = resolved
			}
			if !executable(info) {
				return fmt.Errorf("the pre-commit hook calls Orbit but is not executable, so git ignores it; run: chmod +x %s", path)
			}
			fmt.Println("[V] The existing pre-commit hook already runs Orbit; left as it is.")
			return nil
		default:
			return fmt.Errorf(`a pre-commit hook already exists and was left as it is:
  %s
To run Orbit as well, add this line to it:
  orbit run || exit 1
Or replace it, keeping a backup, with: orbit init --force`, path)
		}
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := replaceFile(path, hookScript, 0o755); err != nil {
		return err
	}
	fmt.Println("[V] Successfully installed Git pre-commit hook!")
	return nil
}

func isGenerated(hook string) bool {
	hook = strings.ReplaceAll(hook, "\r\n", "\n")
	for _, script := range generatedHooks {
		if hook == script {
			return true
		}
	}
	return false
}

// callsOrbit looks for "orbit run" outside of comments.
func callsOrbit(hook string) bool {
	for line := range strings.Lines(hook) {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") && strings.Contains(line, "orbit run") {
			return true
		}
	}
	return false
}

// backUp copies a file beside itself, never replacing an earlier backup.
func backUp(path string) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	for i := 0; ; i++ {
		name := path + ".orbit-backup"
		if i > 0 {
			name = fmt.Sprintf("%s.%d", name, i)
		}
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		_, err = f.Write(content)
		if err = errors.Join(err, f.Close()); err != nil {
			return fmt.Errorf("could not back up %s: %w", path, err)
		}
		fmt.Printf("[V] Backed up %s to %s\n", filepath.Base(path), name)
		return nil
	}
}

// replaceFile writes a file in one step, so that a failure leaves the old one
// intact. If path is a symlink, the link is replaced and not its target.
func replaceFile(path, content string, mode fs.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".orbit-tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // already renamed on success
	_, err = tmp.WriteString(content)
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
