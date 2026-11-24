package broker

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"thrasymedes/internal/domain/textsafe"
	"thrasymedes/internal/infrastructure/session"
)

const npmManifestLimit = 1 << 20

var (
	npmCheckNames = []string{"test", "build", "lint"}
	errStaleNPM   = errors.New("saved npm check no longer matches the root package.json; start a new session to rediscover project checks")
)

// DiscoverNPMChecks reads a bounded root manifest without running npm or
// inspecting child packages. An absent package-manager declaration defaults to
// npm unless the root has evidence of another package manager.
func (b *Workspace) DiscoverNPMChecks() (checks []session.NPMCheck, skipped []string) {
	scripts := b.npmScripts()
	for _, name := range npmCheckNames {
		entry, exists := scripts[name]
		if !exists {
			continue
		}
		var definition *string
		if json.Unmarshal(entry, &definition) != nil || definition == nil {
			skipped = append(skipped, name)
			continue
		}
		check := session.NPMCheck{Name: name, Argv: npmArgv(*definition), Definition: *definition}
		if _, err := b.npmReview(check); err != nil {
			skipped = append(skipped, name)
			continue
		}
		checks = append(checks, check)
	}
	return checks, skipped
}

// SetNPMChecks installs the saved identities without reading the manifest.
// Missing and changed definitions are refused only when requested, so even a
// stale session can resume and continue using its other tools.
func (b *Workspace) SetNPMChecks(checks []session.NPMCheck) error {
	seen := make(map[string]bool, len(npmCheckNames))
	var saved []session.NPMCheck
	for _, check := range checks {
		if seen[check.Name] {
			return errors.New("invalid saved npm project checks")
		}
		if _, err := b.npmReview(check); err != nil {
			return err
		}
		seen[check.Name] = true
		check.Argv = slices.Clone(check.Argv)
		saved = append(saved, check)
	}
	b.check.npm = saved
	return nil
}

func (b *Workspace) npmScripts() map[string]json.RawMessage {
	parent, name, err := b.checkedParent("package.json")
	if err != nil {
		return nil
	}
	defer parent.Close()
	file, _, err := openRegular(parent, name)
	if err != nil {
		return nil
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, npmManifestLimit+1))
	if err != nil || len(data) > npmManifestLimit || !utf8.Valid(data) {
		return nil
	}
	var pkg map[string]json.RawMessage
	if json.Unmarshal(data, &pkg) != nil {
		return nil
	}
	if manager, exists := pkg["packageManager"]; exists {
		var name string
		if json.Unmarshal(manager, &name) != nil || !strings.HasPrefix(name, "npm@") || len(name) == len("npm@") {
			return nil
		}
	} else {
		for _, lock := range []string{"pnpm-lock.yaml", "yarn.lock", "bun.lock", "bun.lockb"} {
			if _, err := parent.Lstat(lock); !errors.Is(err, fs.ErrNotExist) {
				return nil
			}
		}
	}
	var scripts map[string]json.RawMessage
	if json.Unmarshal(pkg["scripts"], &scripts) != nil {
		return nil
	}
	return scripts
}

// Execute the saved lifecycle body itself, not "npm run <name>". npm would
// reopen mutable project metadata after review and can pick a configurable
// shell, package root, and additional hooks. This intentionally supports the
// POSIX shell body and local dependency binaries, not npm's full lifecycle.
func npmArgv(definition string) []string { return []string{"/bin/sh", "-c", definition} }

func (b *Workspace) npmPath() string {
	return filepath.Join(b.workspace.Name(), "node_modules", ".bin") + ":/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin"
}

func (b *Workspace) npmReview(check session.NPMCheck) (string, error) {
	invalid := errors.New("invalid or unsupported saved npm project check")
	if !slices.Contains(npmCheckNames, check.Name) || !slices.Equal(check.Argv, npmArgv(check.Definition)) ||
		len(check.Definition) > reviewLimit || !utf8.ValidString(check.Definition) ||
		strings.ContainsAny(check.Definition, "\x00\ufffd") || textsafe.ContainsSecret(check.Definition, b.secrets...) ||
		strings.Contains(b.workspace.Name(), ":") || textsafe.ContainsSecret(b.npmPath(), b.secrets...) {
		return "", invalid
	}
	quoted := make([]string, len(check.Argv))
	for i, arg := range check.Argv {
		quoted[i] = strconv.QuoteToASCII(arg)
	}
	review := fmt.Sprintf("\nRun npm project check %q in workspace %s\npackage.json scripts.%s: %s\nargv: [%s]\nPATH: %s\nRuns the pinned body directly: no automatic npm hooks, npm configuration, or npm lifecycle variables.",
		check.Name, strconv.QuoteToASCII(b.workspace.Name()), check.Name, strconv.QuoteToASCII(check.Definition),
		strings.Join(quoted, ", "), strconv.QuoteToASCII(b.npmPath()))
	if len(review) > reviewLimit {
		return "", invalid
	}
	return review, nil
}

func (b *Workspace) verifyNPMCheck(check session.NPMCheck) error {
	var current *string
	if json.Unmarshal(b.npmScripts()[check.Name], &current) != nil || current == nil || *current != check.Definition {
		return errStaleNPM
	}
	return nil
}
