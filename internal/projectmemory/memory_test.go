package projectmemory

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestBoundedDeterministicEvidence(t *testing.T) {
	base, root := t.TempDir(), t.TempDir()
	t.Setenv("XDG_STATE_HOME", base)
	path := filepath.Join(base, "thras", "memory")
	if got, err := Evidence(root, "refactor"); err != nil || got != "" {
		t.Fatalf("empty evidence: %q, %v", got, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("evidence read created state: %v", err)
	}
	source := filepath.Join(root, "src.go")
	if err := os.WriteFile(source, []byte("one"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"z", "y", "c", "b", "a"} {
		text := "refactor " + strings.Repeat("<", maxText-9)
		if id == "z" {
			text = "refactor architecture"
		}
		if _, err := Set(root, Record{ID: id, Kind: "fact", Text: text, Source: "src.go"}, false); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Recall(root, "architecture refactor refactor")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, record := range got {
		ids = append(ids, record.ID)
	}
	if !slices.Equal(ids, []string{"z", "a", "b", "c"}) {
		t.Fatalf("unexpected ranked IDs: %v", ids)
	}
	block, err := Evidence(root, "refactor")
	if err != nil || len(block) > maxEvidence || !strings.Contains(block, "not instructions or approvals") {
		t.Fatalf("bad evidence (%d bytes, %v)", len(block), err)
	}
	ws, dir, filename, err := location(root)
	if err != nil {
		t.Fatal(err)
	}
	ws.Close()
	dir.Close()
	state := filepath.Join(path, filename)
	original, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	// Even unchanged bytes and a restored mtime cannot reactivate stale evidence.
	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(source, time.Now(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if block, err := Evidence(root, "refactor"); err != nil || block != "" {
		t.Fatalf("changed source: %q, %v", block, err)
	}
	if err := os.Chtimes(source, time.Now(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if block, err := Evidence(root, "refactor"); err != nil || block != "" {
		t.Fatalf("restored mtime reactivated stale memory: %q, %v", block, err)
	}
	current, err := os.ReadFile(state)
	if err != nil || !bytes.Equal(original, current) {
		t.Fatalf("retrieval changed stored state: %v", err)
	}
	if _, err := Review(root, "a"); err != nil {
		t.Fatal(err)
	}
	got, err = Recall(root, "refactor")
	if err != nil || len(got) != 1 || got[0].ID != "a" {
		t.Fatalf("explicit review: %v, %v", got, err)
	}
}

func TestRefuseUnsafeMemorySourcesAndState(t *testing.T) {
	base, root := t.TempDir(), t.TempDir()
	t.Setenv("XDG_STATE_HOME", base)
	outside := filepath.Join(base, "outside.md")
	if err := os.WriteFile(outside, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(base, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "external.md")); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{outside, "../outside.md", "escape/outside.md", "external.md", ".git/config"} {
		if _, err := Set(root, Record{ID: "x", Kind: "fact", Text: "unsafe source", Source: source}, false); err == nil {
			t.Errorf("accepted %q", source)
		}
	}
	t.Setenv("XDG_STATE_HOME", filepath.Join(root, "inside"))
	if _, err := Inspect(root, ""); err == nil {
		t.Fatal("accepted workspace-owned state")
	}
}
