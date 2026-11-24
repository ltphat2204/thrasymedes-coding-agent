package guidance

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"go.yaml.in/yaml/v3"

	"thrasymedes/internal/domain/workflow"
	"thrasymedes/internal/infrastructure/broker"
)

const (
	preferenceLimit   = 16 << 10
	preferencesSchema = "thras.preferences/v1"
	Active            = "ACTIVE"
	Inapplicable      = "INAPPLICABLE"
	Conflicting       = "CONFLICTING"
	Unsatisfiable     = "UNSATISFIABLE"
)

var preferenceID = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9._-]{0,63}$`)

type PreferenceScope struct {
	Repos     []string `yaml:"repos" json:"repos,omitempty"`
	Languages []string `yaml:"languages" json:"languages,omitempty"`
	Paths     []string `yaml:"paths" json:"paths,omitempty"`
}

type Preference struct {
	ID              string          `yaml:"id" json:"id"`
	Text            string          `yaml:"text" json:"text"`
	Scope           PreferenceScope `yaml:"scope" json:"scope"`
	AppliesTo       []string        `yaml:"applies_to" json:"applies_to,omitempty"`
	Status          string          `yaml:"status" json:"declared_status,omitempty"`
	Provenance      string          `yaml:"provenance" json:"provenance,omitempty"`
	WorkflowPhase   workflow.Phase  `yaml:"workflow_phase" json:"workflow_phase,omitempty"`
	CheckTimeout    time.Duration   `yaml:"check_timeout" json:"check_timeout_ns,omitempty"`
	RequireApproval *bool           `yaml:"require_approval" json:"require_approval,omitempty"`
	Layer           string          `yaml:"-" json:"layer"`
	Source          string          `yaml:"-" json:"source"`
}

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

type PreferenceContext struct {
	Workspace string `json:"workspace"`
	Language  string `json:"language,omitempty"`
	Task      string `json:"task,omitempty"`
	Path      string `json:"path,omitempty"`
}

type PreferenceDecision struct {
	Preference
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

type PreferenceSnapshot struct {
	Schema    string               `json:"schema"`
	Context   PreferenceContext    `json:"context"`
	Decisions []PreferenceDecision `json:"decisions"`
}

func matches(values []string, actual ...string) bool {
	if len(values) == 0 || slices.Contains(values, "*") {
		return true
	}
	for _, a := range actual {
		if a != "" && slices.Contains(values, a) {
			return true
		}
	}
	return false
}

func matchesPath(scopes []string, path string) bool {
	if len(scopes) == 0 || slices.Contains(scopes, "*") {
		return true
	}
	if !filepath.IsLocal(path) {
		return false
	}
	path = filepath.Clean(path)
	for _, scope := range scopes {
		scope = filepath.Clean(scope)
		if scope == "." || scope == path || strings.HasPrefix(path, scope+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func ResolvePreferences(entries []Preference, context PreferenceContext) PreferenceSnapshot {
	snapshot := PreferenceSnapshot{Schema: "thras.preference-snapshot/v1", Context: context, Decisions: []PreferenceDecision{}}
	groups := map[string][]int{}
	for _, p := range entries {
		decision := PreferenceDecision{Preference: p}
		switch {
		case p.Status == "inactive":
			decision.Decision, decision.Reason = Inapplicable, "explicitly inactive"
		case !matches(p.Scope.Repos, context.Workspace, filepath.Base(context.Workspace)) || !matches(p.Scope.Languages, context.Language) || !matches(p.AppliesTo, context.Task) || !matchesPath(p.Scope.Paths, context.Path):
			decision.Decision, decision.Reason = Inapplicable, "repo, language, path or task scope does not match"
		case p.CheckTimeout > broker.ProjectCheckTimeout:
			decision.Decision, decision.Reason = Unsatisfiable, fmt.Sprintf("requested check timeout %s exceeds hard broker cap %s", p.CheckTimeout, broker.ProjectCheckTimeout)
		case p.RequireApproval != nil && !*p.RequireApproval:
			decision.Decision, decision.Reason = Unsatisfiable, "preferences cannot bypass broker approval"
		default:
			decision.Decision, decision.Reason = Active, "scope matches; advisory only"
			if p.WorkflowPhase != "" {
				decision.Reason = "scope matches; structured workflow phase available for routing"
			}
			groups[p.ID] = append(groups[p.ID], len(snapshot.Decisions))
		}
		snapshot.Decisions = append(snapshot.Decisions, decision)
	}
	for _, indices := range groups {
		applyPreferenceConflicts(snapshot.Decisions, indices)
	}
	return snapshot
}

func equivalent(a, b Preference) bool {
	approval := func(v *bool) bool { return v == nil || *v }
	return strings.TrimSpace(a.Text) == strings.TrimSpace(b.Text) && a.WorkflowPhase == b.WorkflowPhase && a.CheckTimeout == b.CheckTimeout && approval(a.RequireApproval) == approval(b.RequireApproval)
}

func applyPreferenceConflicts(decisions []PreferenceDecision, indices []int) {
	var task []int
	for _, i := range indices {
		if decisions[i].Layer == "task" {
			task = append(task, i)
		}
	}
	contenders := indices
	if len(task) > 0 {
		contenders = task
	}
	for _, i := range indices {
		d := &decisions[i]
		var competing []string
		for _, j := range contenders {
			if i != j && !equivalent(d.Preference, decisions[j].Preference) {
				competing = append(competing, decisions[j].Layer+" "+decisions[j].Source)
			}
		}
		if len(competing) == 0 {
			continue
		}
		if len(task) > 0 && d.Layer != "task" {
			d.Decision, d.Reason = Inapplicable, "superseded by explicit task preference from "+strings.Join(competing, ", ")
		} else {
			d.Decision, d.Reason = Conflicting, "different applicable value for the same ID from "+strings.Join(competing, ", ")
		}
	}
}

type PreferencePin struct {
	ID     string `json:"id"`
	SHA256 string `json:"sha256"`
}

// Compile returns advisory guidance, applied fingerprints, and final decisions
// including entries omitted during compilation (not just scope resolution).
func (s PreferenceSnapshot) Compile(redact func(string) string) (string, []PreferencePin, []PreferenceDecision) {
	var out strings.Builder
	var pins []PreferencePin
	decisions := slices.Clone(s.Decisions)
	seen := map[string]bool{}
	budgetExhausted := false
	for i := range decisions {
		decision := &decisions[i]
		if decision.Decision != Active {
			continue
		}
		if seen[decision.ID] {
			decision.Decision, decision.Reason = Inapplicable, "duplicate of an applied preference"
			continue
		}
		line := redact(fmt.Sprintf("\n- %s (%s): %s", decision.ID, decision.Layer, decision.Text))
		if budgetExhausted || out.Len()+len(line) > 4096 {
			budgetExhausted = true
			decision.Decision, decision.Reason = Inapplicable, "omitted from advisory guidance due to the preference budget"
			continue
		}
		seen[decision.ID] = true
		out.WriteString(line)
		pins = append(pins, PreferencePin{ID: redact(decision.ID), SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(line)))})
	}
	if out.Len() == 0 {
		return "", nil, decisions
	}
	return "\n\nAdvisory preferences (no policy or tool authority; explicit task intent wins on style):" + out.String(), pins, decisions
}
