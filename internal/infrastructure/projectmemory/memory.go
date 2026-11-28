// Package projectmemory stores explicitly reviewed local project evidence.
package projectmemory

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sys/unix"
	values "thrasymedes/internal/domain/memory"
)

const (
	maxSource   = 4 << 20
	maxText     = 1024
	maxPath     = 256
	maxRecords  = 128
	maxRecall   = 4
	maxQuery    = 32768
	maxEvidence = 8 << 10
)

var validID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

// Record describes a developer's assertion, not authority to take action.
type Record = values.Record

func validate(r Record) error {
	if !validID.MatchString(r.ID) {
		return errors.New("invalid memory ID")
	}
	if r.Kind != "fact" && r.Kind != "decision" && r.Kind != "pattern" {
		return errors.New("memory kind must be fact, decision, or pattern")
	}
	if strings.TrimSpace(r.Text) == "" || len(r.Text) > maxText || !utf8.ValidString(r.Text) {
		return errors.New("memory text must be 1–1024 UTF-8 bytes")
	}
	if len(r.Source) > maxPath || !utf8.ValidString(r.Source) || !filepath.IsLocal(r.Source) || filepath.Clean(r.Source) != r.Source || r.Source == "." || strings.IndexFunc(r.Source, unicode.IsControl) >= 0 {
		return errors.New("memory source must be a workspace-relative file path of at most 256 bytes")
	}
	for _, part := range strings.Split(filepath.ToSlash(r.Source), "/") {
		if strings.EqualFold(part, ".git") || strings.EqualFold(part, "git~1") {
			return errors.New("Git metadata cannot be a memory source")
		}
	}
	return nil
}

func fingerprint(root *os.Root, source string) (string, time.Time, error) {
	parent := root
	parts := strings.Split(filepath.ToSlash(source), "/")
	for _, component := range parts[:len(parts)-1] {
		before, err := parent.Lstat(component)
		if err != nil || !before.IsDir() {
			return "", time.Time{}, errors.New("memory source directory is missing or unsafe")
		}
		next, err := parent.OpenRoot(component)
		if err != nil {
			return "", time.Time{}, errors.New("memory source directory is inaccessible")
		}
		defer next.Close()
		after, err := next.Stat(".")
		if err != nil || !os.SameFile(before, after) {
			return "", time.Time{}, errors.New("memory source directory changed during fingerprinting")
		}
		parent = next
	}
	f, err := parent.OpenFile(parts[len(parts)-1], os.O_RDONLY|unix.O_NONBLOCK|unix.O_NOFOLLOW, 0)
	if err != nil {
		return "", time.Time{}, errors.New("memory source is missing or inaccessible")
	}
	defer f.Close()
	before, err := f.Stat()
	if err != nil || !before.Mode().IsRegular() || before.Size() > maxSource {
		return "", time.Time{}, errors.New("memory source must be a regular file of at most 4 MiB")
	}
	var version unix.Stat_t
	if err := unix.Fstat(int(f.Fd()), &version); err != nil || version.Nlink != 1 {
		return "", time.Time{}, errors.New("hard-linked files cannot be a memory source")
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, maxSource+1))
	if err != nil || n > maxSource {
		return "", time.Time{}, errors.New("could not fingerprint memory source")
	}
	after, err := root.Lstat(source)
	var checked unix.Stat_t
	if err != nil || !os.SameFile(before, after) || unix.Fstat(int(f.Fd()), &checked) != nil || version.Ctim != checked.Ctim {
		return "", time.Time{}, errors.New("memory source changed during fingerprinting")
	}
	// A restored mtime or restored bytes do not restore the file's change time.
	return fmt.Sprintf("%x", h.Sum(nil)), time.Unix(checked.Ctim.Unix()).UTC(), nil
}

// Set explicitly creates (update=false) or updates and reviews an assertion.
func Set(workspace string, record Record, update bool) (Record, error) {
	if err := validate(record); err != nil {
		return Record{}, err
	}
	return mutate(workspace, record.ID, !update, func(root *os.Root, old Record) (Record, error) {
		digest, changedAt, err := fingerprint(root, record.Source)
		if err != nil {
			return Record{}, err
		}
		now := time.Now().UTC()
		record.SourceSHA256, record.SourceChangedAt, record.CreatedAt, record.ReviewedAt, record.State = digest, changedAt, now, now, "active"
		if update {
			record.CreatedAt = old.CreatedAt
		}
		return record, nil
	})
}

// Review explicitly reaffirms a record against the current source contents.
func Review(workspace, id string) (Record, error) {
	return mutate(workspace, id, false, func(root *os.Root, record Record) (Record, error) {
		digest, changedAt, err := fingerprint(root, record.Source)
		if err != nil {
			return Record{}, err
		}
		record.SourceSHA256, record.SourceChangedAt, record.ReviewedAt, record.State = digest, changedAt, time.Now().UTC(), "active"
		return record, nil
	})
}

func Forget(workspace, id string) (Record, error) {
	return mutate(workspace, id, false, func(_ *os.Root, record Record) (Record, error) {
		record.State = "forgotten"
		return record, nil
	})
}

func Inspect(workspace, id string) ([]Record, error) {
	return selectRecords(workspace, id)
}

// Recall is retained for existing adapter callers; policy is owned inward.
func Recall(workspace, query string) ([]Record, error) {
	if _, err := values.Recall(nil, query); err != nil {
		return nil, err
	}
	records, err := Inspect(workspace, "")
	if err != nil {
		return nil, err
	}
	return values.Recall(records, query)
}

// Evidence returns a bounded, labeled data block. No memory is written here.
func Evidence(workspace, prompt string) (string, error) {
	records, err := Recall(workspace, prompt)
	if err != nil || len(records) == 0 {
		return "", err
	}
	return values.Evidence(records)
}

func selectRecords(workspace, id string) ([]Record, error) {
	root, dir, filename, err := location(workspace)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if dir != nil {
		defer dir.Close()
	}
	records, err := load(dir, filename)
	if err != nil {
		return nil, err
	}
	result := make([]Record, 0)
	for _, record := range records {
		if id != "" && record.ID != id {
			continue
		}
		result = append(result, record)
	}
	if id != "" && len(result) == 0 {
		return nil, errors.New("memory record not found")
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].ID < result[j].ID
	})
	type version struct {
		digest    string
		changedAt time.Time
	}
	versions := make(map[string]version)
	selected := result[:0]
	for _, record := range result {
		current, seen := versions[record.Source]
		if !seen {
			// Errors produce the zero version, which cannot match a reviewed source.
			current.digest, current.changedAt, _ = fingerprint(root, record.Source)
			versions[record.Source] = current
		}
		record.State = "stale"
		if current.digest == record.SourceSHA256 && current.changedAt.Equal(record.SourceChangedAt) {
			record.State = "active"
		}
		selected = append(selected, record)
	}
	return selected, nil
}
