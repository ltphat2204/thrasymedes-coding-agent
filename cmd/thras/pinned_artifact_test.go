package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// The preflight seam is the production process boundary, not entrypoint called
// inside a Go test executable. /bin/echo makes an accidental test wrapper visible.
func TestPinnedArtifactCommandUsesProductionArguments(t *testing.T) {
	if os.Getenv("M9_PIN_NEGATIVE") == "" {
		data, err := os.ReadFile("/bin/echo")
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("M9_PREFLIGHT_BINARY", "/bin/echo")
		t.Setenv("M9_PREFLIGHT_SHA256", fmt.Sprintf("%x", sha256.Sum256(data)))
	}
	c := newCLI(t)
	out, err := c.cmd(os.Getenv("M9_PIN_SERVER"), "offline", "--check").CombinedOutput()
	if err != nil || string(out) != "offline --check\n" {
		t.Fatalf("did not execute pinned production argv: %v %q", err, out)
	}
}

func TestPinnedArtifactRejectsNonLoopbackFixture(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestPinnedArtifactCommandUsesProductionArguments$")
	cmd.Env = append(os.Environ(), "M9_PIN_NEGATIVE=", "M9_PIN_SERVER=https://not-scripted.invalid")
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "preflight requires a loopback fixture") {
		t.Fatalf("non-loopback fixture not refused before execution: %v %s", err, out)
	}
}

func TestPinnedArtifactRejectsHashMismatch(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestPinnedArtifactCommandUsesProductionArguments$")
	cmd.Env = append(os.Environ(), "M9_PIN_NEGATIVE=1", "M9_PREFLIGHT_BINARY=/bin/echo", "M9_PREFLIGHT_SHA256="+strings.Repeat("0", 64))
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "artifact SHA-256 mismatch") {
		t.Fatalf("wrong artifact not refused before execution: %v %s", err, out)
	}
}
