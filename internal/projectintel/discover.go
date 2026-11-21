// Package projectintel inspects Node project metadata without executing it.
package projectintel

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const manifestLimit = 1 << 20
const resultLimit = 256

type Package struct {
	Path    string   `json:"path"`
	Name    string   `json:"name,omitempty"`
	Scripts []string `json:"scripts,omitempty"`
}

type Project struct {
	Manager    string    `json:"manager,omitempty"`
	Lockfiles  []string  `json:"lockfiles,omitempty"`
	TypeScript []string  `json:"typescript_configs,omitempty"`
	Packages   []Package `json:"packages,omitempty"`
	Truncated  bool      `json:"truncated,omitempty"`
}

// Discover reads only package manifests and conventional metadata files beneath root.
// It never follows symlinks, invokes package managers, or runs workspace declarations.
func Discover(root string) (Project, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return Project{}, errors.New("could not resolve project directory")
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return Project{}, errors.New("project directory is unavailable")
	}
	p := Project{}
	for _, name := range []string{"package-lock.json", "npm-shrinkwrap.json", "pnpm-lock.yaml", "yarn.lock", "bun.lock", "bun.lockb"} {
		if regular(filepath.Join(abs, name)) {
			p.Lockfiles = append(p.Lockfiles, name)
		}
	}
	rootManifest, _ := readManifest(filepath.Join(abs, "package.json"))
	if pm, ok := rootManifest["packageManager"].(string); ok {
		p.Manager = strings.SplitN(pm, "@", 2)[0]
	}
	if rootManifest != nil {
		pkg := parsePackage(".", rootManifest)
		p.Packages = append(p.Packages, pkg)
	}
	if patterns, ok := rootManifest["workspaces"].([]any); ok {
		p.scanMembers(abs, patterns)
	}
	if workspaces, ok := rootManifest["workspaces"].(map[string]any); ok {
		if patterns, ok := workspaces["packages"].([]any); ok {
			p.scanMembers(abs, patterns)
		}
	}
	walkErr := filepath.WalkDir(abs, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(abs, path)
		if d.IsDir() && rel != "." && (d.Type()&os.ModeSymlink != 0 || d.Name() == "node_modules" || d.Name() == ".git") {
			return filepath.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if strings.HasSuffix(rel, ".json") && (filepath.Base(rel) == "tsconfig.json" || strings.HasPrefix(filepath.Base(rel), "tsconfig.") && strings.HasSuffix(rel, ".json")) {
			p.TypeScript = append(p.TypeScript, rel)
		}
		return nil
	})
	if walkErr != nil {
		return Project{}, errors.New("could not inspect project metadata")
	}
	sort.Strings(p.Lockfiles)
	sort.Strings(p.TypeScript)
	if len(p.Packages) > resultLimit {
		p.Packages = p.Packages[:resultLimit]
		p.Truncated = true
	}
	if len(p.TypeScript) > resultLimit {
		p.TypeScript = p.TypeScript[:resultLimit]
		p.Truncated = true
	}
	return p, nil
}

func (p *Project) scanMembers(root string, patterns []any) {
	for _, raw := range patterns {
		pattern, ok := raw.(string)
		if !ok || strings.Contains(pattern, "..") || strings.HasPrefix(pattern, "/") {
			continue
		}
		matches, _ := filepath.Glob(filepath.Join(root, filepath.FromSlash(pattern), "package.json"))
		for _, path := range matches {
			if !regular(path) {
				continue
			}
			data, err := readManifest(path)
			if err != nil {
				continue
			}
			rel, err := filepath.Rel(root, filepath.Dir(path))
			if err != nil {
				continue
			}
			name := filepath.ToSlash(rel)
			if name == "." {
				continue
			}
			p.Packages = append(p.Packages, parsePackage(name, data))
			if len(p.Packages) >= resultLimit+1 {
				p.Truncated = true
				return
			}
		}
	}
	sort.Slice(p.Packages, func(i, j int) bool { return p.Packages[i].Path < p.Packages[j].Path })
}

func parsePackage(path string, data map[string]any) Package {
	pkg := Package{Path: path}
	pkg.Name, _ = data["name"].(string)
	if scripts, ok := data["scripts"].(map[string]any); ok {
		for name := range scripts {
			pkg.Scripts = append(pkg.Scripts, name)
		}
		sort.Strings(pkg.Scripts)
	}
	return pkg
}

func readManifest(path string) (map[string]any, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > manifestLimit {
		return nil, errors.New("invalid package manifest")
	}
	b, err := io.ReadAll(io.LimitReader(f, manifestLimit+1))
	if err != nil || len(b) > manifestLimit {
		return nil, errors.New("package manifest too large")
	}
	var result map[string]any
	if json.Unmarshal(b, &result) != nil {
		return nil, errors.New("invalid package manifest")
	}
	return result, nil
}

func regular(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular()
}
