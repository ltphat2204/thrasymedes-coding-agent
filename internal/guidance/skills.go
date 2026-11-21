package guidance

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

const (
	skillHeaderLimit = 8 << 10
	skillBodyLimit   = 32 << 10
	skillCountLimit  = 128
)

var skillName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

type Skill struct {
	Name        string `json:"name" yaml:"name"`
	Description string `json:"description" yaml:"description"`
	Source      string `json:"source" yaml:"-"`
	directory   string
}

type Skills struct {
	Entries  []Skill  `json:"entries"`
	Refusals []string `json:"refusals"`
}

func skillRoot(workspace string) (*os.Root, error) {
	root, err := openWorkspace(workspace)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	agents, err := openDir(root, ".agents", false, false)
	if err != nil {
		return nil, err
	}
	defer agents.Close()
	return openDir(agents, "skills", false, false)
}

func skillMetadata(reader *bufio.Reader) (Skill, error) {
	var skill Skill
	first, err := reader.ReadString('\n')
	if err != nil || strings.TrimRight(first, "\r\n") != "---" {
		return skill, errors.New("missing bounded YAML frontmatter")
	}
	var header bytes.Buffer
	for {
		line, err := reader.ReadString('\n')
		total := header.Len() + len(line) + len(first)
		if total > skillHeaderLimit || (err != nil && (!errors.Is(err, io.EOF) || total == skillHeaderLimit)) {
			return skill, errors.New("invalid or oversized YAML frontmatter")
		}
		if strings.TrimRight(line, "\r\n") == "---" {
			break
		}
		if err != nil {
			return skill, errors.New("missing closing YAML frontmatter delimiter")
		}
		header.WriteString(line)
	}
	decoder := yaml.NewDecoder(&header)
	if !utf8.Valid(header.Bytes()) || decoder.Decode(&skill) != nil || decoder.Decode(new(any)) != io.EOF || len(skill.Name) > 64 || !skillName.MatchString(skill.Name) || strings.TrimSpace(skill.Description) == "" || len(skill.Description) > 1024 {
		return Skill{}, errors.New("invalid skill name or description")
	}
	return skill, nil
}

func discoverSkills(root *os.Root) (Skills, error) {
	result := Skills{Entries: []Skill{}, Refusals: []string{}}
	folder, err := root.Open(".")
	if err != nil {
		return result, err
	}
	defer folder.Close()
	entries, err := folder.ReadDir(skillCountLimit + 1)
	if err != nil && !errors.Is(err, io.EOF) {
		return result, err
	}
	if len(entries) > skillCountLimit {
		return result, errors.New("workspace skill-directory limit exceeded")
	}
	slices.SortFunc(entries, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() && entry.Type()&os.ModeSymlink == 0 {
			continue
		}
		skill, err := func() (Skill, error) {
			sub, err := openDir(root, name, false, false)
			if err != nil {
				return Skill{}, err
			}
			defer sub.Close()
			file, err := openFile(sub, "SKILL.md", false)
			if err != nil {
				return Skill{}, err
			}
			defer file.Close()
			return skillMetadata(bufio.NewReader(io.LimitReader(file, skillHeaderLimit)))
		}()
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			result.Refusals = append(result.Refusals, fmt.Sprintf("%q: %s", name, err))
			continue
		}
		skill.directory = name
		skill.Source = filepath.Join(root.Name(), name, "SKILL.md")
		result.Entries = append(result.Entries, skill)
	}
	counts := map[string]int{}
	for _, entry := range result.Entries {
		counts[entry.Name]++
	}
	seen := map[string]bool{}
	for _, entry := range result.Entries {
		if counts[entry.Name] > 1 && !seen[entry.Name] {
			result.Refusals = append(result.Refusals, fmt.Sprintf("duplicate skill name %q", entry.Name))
			seen[entry.Name] = true
		}
	}
	return result, nil
}

func DiscoverSkills(workspace string) (Skills, error) {
	root, err := skillRoot(workspace)
	if errors.Is(err, os.ErrNotExist) {
		return Skills{Entries: []Skill{}, Refusals: []string{}}, nil
	}
	if err != nil {
		return Skills{}, err
	}
	defer root.Close()
	return discoverSkills(root)
}

// SelectedSkill returns a model-facing body only after explicit selection.
func SelectedSkill(workspace, name string) (string, error) {
	body, err := ReadSkill(workspace, name, "")
	if err == nil && len(body) > 8<<10 {
		return "", errors.New("selected skill exceeds 8192 byte model guidance limit")
	}
	return body, err
}

// ReadSkill reads the selected body (reference == "") or a skill-relative
// reference as bounded text. It never interprets or executes the contents.
func ReadSkill(workspace, name, reference string) (string, error) {
	root, err := skillRoot(workspace)
	if err != nil {
		return "", err
	}
	defer root.Close()
	inventory, err := discoverSkills(root)
	if err != nil {
		return "", err
	}
	var chosen Skill
	for _, skill := range inventory.Entries {
		if skill.Name != name {
			continue
		}
		if chosen.Name != "" {
			return "", fmt.Errorf("duplicate skill name %q", name)
		}
		chosen = skill
	}
	if chosen.Name == "" {
		return "", errors.New("skill not found or unsafe; see resources explain")
	}
	sub, err := openDir(root, chosen.directory, false, false)
	if err != nil {
		return "", err
	}
	defer sub.Close()
	file, err := openFile(sub, "SKILL.md", false)
	if err != nil {
		return "", err
	}
	defer file.Close()
	// Revalidate the metadata on the same file handle used for the body.
	header := bufio.NewReader(io.LimitReader(file, skillHeaderLimit))
	current, err := skillMetadata(header)
	if err != nil {
		return "", err
	}
	if current.Name != chosen.Name || current.Description != chosen.Description {
		return "", errors.New("skill metadata changed during selection")
	}
	if reference == "" {
		body, err := boundedText(io.MultiReader(io.LimitReader(header, int64(header.Buffered())), file), skillBodyLimit)
		return string(body), err
	}
	if !filepath.IsLocal(reference) || reference == "." || len(reference) > 512 {
		return "", errors.New("invalid skill reference path")
	}
	parts := strings.Split(reference, string(filepath.Separator))
	for _, part := range parts {
		if part == "" || part == ".." || part == "." {
			return "", errors.New("invalid skill reference path")
		}
	}
	for _, part := range parts[:len(parts)-1] {
		next, err := openDir(sub, part, false, false)
		if err != nil {
			return "", err
		}
		defer next.Close()
		sub = next
	}
	data, err := readText(sub, parts[len(parts)-1], false, skillBodyLimit)
	return string(data), err
}
