package guidance

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"go.yaml.in/yaml/v3"

	values "thrasymedes/internal/domain/guidance"
	"thrasymedes/internal/domain/workflow"
)

const (
	preferenceLimit   = 16 << 10
	preferencesSchema = "thras.preferences/v1"
)

var preferenceID = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9._-]{0,63}$`)

type Preference = values.Preference

type preferencesFile struct {
	Schema      string       `yaml:"schema"`
	Preferences []Preference `yaml:"preferences"`
}

func parsePreferences(data []byte, layer, source string) ([]Preference, error) {
	var file preferencesFile
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if decoder.Decode(&file) != nil || file.Schema != preferencesSchema || decoder.Decode(new(any)) != io.EOF || len(file.Preferences) > 32 {
		return nil, fmt.Errorf("invalid %s preference file: %s", layer, source)
	}
	for index := range file.Preferences {
		p := &file.Preferences[index]
		if !preferenceID.MatchString(p.ID) || strings.TrimSpace(p.Text) == "" || len(p.Text) > 768 || (p.Status != "" && p.Status != "active" && p.Status != "inactive") || len(p.Provenance) > 256 || p.CheckTimeout < 0 {
			return nil, fmt.Errorf("invalid %s preference at entry %d", layer, index+1)
		}
		if p.WorkflowPhase != "" && !workflow.OptionalPhase(p.WorkflowPhase) {
			return nil, fmt.Errorf("invalid workflow phase at entry %d", index+1)
		}
		for _, scope := range [][]string{p.Scope.Repos, p.Scope.Languages, p.Scope.Paths, p.AppliesTo} {
			if len(scope) > 16 {
				return nil, fmt.Errorf("too many scope values at entry %d", index+1)
			}
			for _, value := range scope {
				if strings.TrimSpace(value) == "" || len(value) > 512 {
					return nil, fmt.Errorf("invalid scope at entry %d", index+1)
				}
			}
		}
		for _, path := range p.Scope.Paths {
			if !filepath.IsLocal(path) {
				return nil, fmt.Errorf("scope path must be workspace-relative at entry %d", index+1)
			}
		}
		p.Layer, p.Source = layer, source
	}
	return file.Preferences, nil
}

func preferenceRoot(workspace, layer string, create bool) (*os.Root, error) {
	if layer == "user" {
		return configRoot(workspace, create)
	}
	if layer != "project" {
		return nil, errors.New("preference scope must be user or project")
	}
	root, err := openWorkspace(workspace)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return openDir(root, ".thras", false, create)
}

func LoadPreferences(workspace string) ([]Preference, error) {
	var result []Preference
	for _, layer := range []string{"user", "project"} {
		prefs, err := loadPreferences(workspace, layer)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		result = append(result, prefs...)
	}
	return result, nil
}

func loadPreferences(workspace, layer string) ([]Preference, error) {
	root, err := preferenceRoot(workspace, layer, false)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	data, err := readText(root, "preferences.yaml", layer == "user", preferenceLimit)
	if err != nil {
		return nil, err
	}
	return parsePreferences(data, layer, filepath.Join(root.Name(), "preferences.yaml"))
}

func preferenceInput(path string) ([]byte, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("preference input must be a regular file")
	}
	return boundedText(file, preferenceLimit)
}

func LoadTaskPreferences(path string) ([]Preference, error) {
	data, err := preferenceInput(path)
	if err != nil {
		return nil, err
	}
	return parsePreferences(data, "task", path)
}

// EditPreferences atomically replaces one durable source with an explicitly
// supplied, validated document. No command or model tool invokes it implicitly.
func EditPreferences(workspace, layer, path string) error {
	data, err := preferenceInput(path)
	if err != nil {
		return err
	}
	if _, err := parsePreferences(data, layer, path); err != nil {
		return err
	}
	root, err := preferenceRoot(workspace, layer, true)
	if err != nil {
		return err
	}
	defer root.Close()
	const target = "preferences.yaml"
	if info, err := root.Lstat(target); (err == nil && !safeRegular(info, layer == "user")) || (err != nil && !errors.Is(err, os.ErrNotExist)) {
		return errors.New("unsafe preferences.yaml destination")
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return err
	}
	temp := fmt.Sprintf(".preferences-%x", random)
	file, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(temp)
	_, writeErr := file.Write(data)
	if writeErr == nil {
		writeErr = file.Sync()
	}
	if err := file.Close(); err != nil || writeErr != nil {
		return errors.Join(writeErr, err)
	}
	return root.Rename(temp, target)
}
