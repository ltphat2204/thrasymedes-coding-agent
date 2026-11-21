package broker

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const gitBoundaryRefusal = "tool unavailable: the broker cannot enforce the Git approval boundary for this tool; verify independently outside the managed task"

func gitMetadataPresent(root *os.Root) bool {
	if _, err := root.Lstat(".git"); !errors.Is(err, os.ErrNotExist) {
		return true
	}
	for dir := filepath.Dir(root.Name()); ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); !errors.Is(err, os.ErrNotExist) {
			return true
		}
		if dir == filepath.Dir(dir) {
			return false
		}
	}
}

func (b *Workspace) GitBacked() bool { return b.gitBacked || gitMetadataPresent(b.workspace) }

func (b *Workspace) gitToolDenied(name string) bool {
	if name == checkTool || name == mcpCall {
		return b.GitBacked()
	}
	for _, op := range lspOperations {
		if name == op.name {
			return b.GitBacked()
		}
	}
	return false
}

// Git inspection must not refresh the index or run hooks/fsmonitor. The Git
// executable and environment are independent of the workspace and provider.
func (b *Workspace) inspectGit(ctx context.Context, limit int, config, args []string) ([]byte, error) {
	if !b.workspaceStillSelected() || b.unsupportedPathRoot(b.workspace) {
		return nil, errors.New("Git checkout changed during inspection")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	argv := []string{"--no-optional-locks", "--work-tree=" + b.workspace.Name(), "-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null"}
	argv = append(argv, config...)
	argv = append(argv, args...)
	cmd := exec.CommandContext(ctx, "/usr/bin/git", argv...)
	cmd.Dir = b.workspace.Name()
	cmd.Env = []string{"LC_ALL=C", "PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_NO_LAZY_FETCH=1", "GIT_TERMINAL_PROMPT=0", "GIT_CEILING_DIRECTORIES=" + b.workspace.Name()}
	output := &limitedGitOutput{limit: limit}
	cmd.Stdout = output
	err := cmd.Run()
	if output.exceeded {
		return nil, errors.New("Git inspection exceeded the output limit")
	}
	return output.Bytes(), err
}

type limitedGitOutput struct {
	bytes.Buffer
	limit    int
	exceeded bool
}

func (b *limitedGitOutput) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.Len() {
		b.exceeded = true
		return 0, errors.New("output limit exceeded")
	}
	return b.Buffer.Write(p)
}

func (b *Workspace) stagedBaseline(ctx context.Context, path string) ([]byte, error) {
	if _, err := b.workspace.Lstat(".git"); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, errors.New("could not inspect Git metadata for the staged baseline")
	}
	out, err := b.inspectGit(ctx, 32768, nil, []string{"--literal-pathspecs", "ls-files", "--stage", "-z", "--", path})
	if err != nil {
		return nil, errors.New("could not read the staged baseline")
	}
	return out, nil
}

func (b *Workspace) GitStatus(ctx context.Context) (string, error) {
	if _, err := b.workspace.Lstat(".git"); err != nil {
		return "", errors.New("selected workspace is not a Git checkout")
	}
	keys, err := b.inspectGit(ctx, 32768, nil, []string{"config", "--null", "--name-only", "--get-regexp", `^filter\..*\.(clean|process|required)$`})
	var code *exec.ExitError
	if err != nil && !(errors.As(err, &code) && code.ExitCode() == 1) {
		return "", errors.New("could not inspect Git filter settings")
	}
	var config []string
	for key := range strings.SplitSeq(string(keys), "\x00") {
		if key == "" {
			continue
		}
		value := ""
		if strings.HasSuffix(key, ".required") {
			value = "false"
		}
		config = append(config, "-c", key+"="+value)
	}
	// Show staged and checked-out Gitlink changes, but do not run nested
	// worktree comparisons under a submodule's own filter configuration.
	out, err := b.inspectGit(ctx, 1<<20, config, []string{"-c", "core.quotePath=true", "status", "--porcelain=v1", "--untracked-files=normal", "--ignore-submodules=dirty", "--no-renames"})
	if err != nil {
		return "", errors.New("could not inspect Git status")
	}
	return string(out), nil
}
