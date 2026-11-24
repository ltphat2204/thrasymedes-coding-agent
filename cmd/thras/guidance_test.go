package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestM5GuidanceCLI(t *testing.T) {
	c := newCLI(t)
	c.file("AGENTS.md", "ancestor-hidden")
	c.workspace = filepath.Join(c.workspace, "repo")
	c.file(".git/HEAD", "ref: refs/heads/main\n")
	c.file("AGENTS.md", "Style: project-loser\n- Always print a footer.\nWrap up with a closing note.\nproject-visible")
	c.file("sub/AGENTS.md", "nested-hidden")
	c.file(".agents/skills/example/SKILL.md", "---\nname: example\ndescription: Metadata only\n---\nselected-body\n")
	c.file(".agents/skills/example/readme.md", "reference-body")
	started := filepath.Join(c.home, "unexpected-process")
	c.file(".agents/skills/example/script.sh", "#!/bin/sh\ntouch '"+started+"'\n")
	c.file(".agents/skills/oversized/SKILL.md", "---\nname: oversized\ndescription: Still discoverable\n---\n"+strings.Repeat("x", 40<<10))
	if err := os.Symlink(filepath.Join(c.home, "outside"), filepath.Join(c.workspace, ".agents/skills/example/escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c.home, "outside"), []byte("escape-secret"), 0600); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(c.home, ".config/thras")
	if err := os.MkdirAll(config, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "AGENTS.md"), []byte("Style: global-winner\nNever print a footer!"), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(server string, success bool, args ...string) string {
		t.Helper()
		cmd := c.cmd(server, args...)
		cmd.Dir = filepath.Join(c.workspace, "sub")
		data, err := cmd.CombinedOutput()
		if (err == nil) != success {
			t.Fatalf("%v: %v\n%s", args, err, data)
		}
		return string(data)
	}
	assert := func(text string, present bool, terms ...string) {
		t.Helper()
		for _, term := range terms {
			if strings.Contains(text, term) != present {
				t.Errorf("contains %q want %t: %s", term, present, text)
			}
		}
	}
	report := run("", true, "resources", "explain")
	assert(report, true, "thras.instructions/v1", "global-winner", "project-loser", "conflict_detection", "free-form prose is unchecked", "action: print a footer", "Wrap up with a closing note.", "Metadata only", "Still discoverable")
	assert(report, false, "nested-hidden", "ancestor-hidden", "selected-body", "escape-secret")
	assert(run("", false, "resources", "skill", "oversized"), true, "exceeds")
	assert(run("", true, "resources", "skill", "example"), true, "selected-body")
	assert(run("", true, "resources", "skill", "example", "readme.md"), true, "reference-body")
	assert(run("", false, "resources", "skill", "example", "escape"), false, "escape-secret")
	assert(run("", false, "resources", "skill", "example", "../oversized/SKILL.md"), true, "invalid skill reference path")
	assert(run("", true, "resources", "skill", "example", "script.sh"), true, started)
	if _, err := os.Stat(started); !os.IsNotExist(err) {
		t.Fatal("reading script started a process")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		assert(body, true, "global-winner", "project-visible", "Never print a footer!", "Wrap up with a closing note.")
		assert(body, false, "project-loser", "Always print a footer.", "nested-hidden", "ancestor-hidden", "script.sh", "reference-body")
		assert(body, strings.Contains(body, "explicit-skill-task"), "selected-body")
		answer(w, "done", nil)
	}))
	defer srv.Close()
	run(srv.URL, true, "run", "hello")
	run(srv.URL, true, "run", "--skill", "example", "explicit-skill-task")
	c.file(".agents/skills/duplicate/SKILL.md", "---\nname: example\ndescription: A duplicate\n---\n")
	assert(run("", true, "resources", "explain"), true, "duplicate skill name")
	assert(run("", false, "resources", "skill", "example"), true, "duplicate skill name")
}

func TestM5RejectsUntrustedGuidance(t *testing.T) {
	c := newCLI(t)
	c.file(".git/objects/placeholder", "")
	c.file(".config/thras/AGENTS.md", "must-not-be-global")
	if err := os.Mkdir(filepath.Join(c.home, ".config"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(c.workspace, ".config/thras"), filepath.Join(c.home, ".config/thras")); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"workspace-home", "linked-config", "git-metadata"} {
		cmd := c.cmd("", "resources", "explain")
		switch kind {
		case "workspace-home":
			cmd.Env = append(cmd.Env, "HOME="+c.workspace)
		case "git-metadata":
			cmd.Dir = filepath.Join(c.workspace, ".git/objects")
		}
		data, err := cmd.CombinedOutput()
		if err == nil || strings.Contains(string(data), "must-not-be-global") {
			t.Errorf("%s: expected refusal without guidance, got %v: %s", kind, err, data)
		}
	}
}

func TestM5PreferencesCLI(t *testing.T) {
	c := newCLI(t)
	write := func(name, yaml string) string {
		c.file(name, "schema: thras.preferences/v1\npreferences:\n"+yaml)
		return filepath.Join(c.workspace, name)
	}
	user := write("user.yaml", "- id: style\n  text: user value\n  scope: {languages: [go]}\n- id: check-time\n  text: longer check\n  check_timeout: 1m\n")
	project := write("project.yaml", "- id: style\n  text: project value\n  applies_to: [bugfix]\n- id: unrelated\n  text: unrelated value\n  scope: {languages: [rust]}\n- id: independent\n  text: independent value\n")
	run := func(args ...string) string {
		t.Helper()
		data, err := c.cmd("", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, data)
		}
		return string(data)
	}
	run("prefs", "edit", "user", user)
	run("prefs", "edit", "project", project)
	report := run("prefs", "explain", "--language", "go", "--task", "bugfix")
	parse := func(report string) map[string]string {
		t.Helper()
		var explained struct {
			Decisions []struct{ Layer, ID, Decision, Reason string }
		}
		if err := json.Unmarshal([]byte(report), &explained); err != nil {
			t.Fatal(err)
		}
		result := map[string]string{}
		for _, d := range explained.Decisions {
			result[d.Layer+":"+d.ID] = d.Decision
			if d.Decision == "CONFLICTING" && !strings.Contains(d.Reason, "preferences.yaml") {
				t.Errorf("conflict did not explain competing source: %s", d.Reason)
			}
		}
		return result
	}
	baseline := parse(report)
	for key, want := range map[string]string{"user:style": "CONFLICTING", "project:style": "CONFLICTING", "user:check-time": "UNSATISFIABLE", "project:unrelated": "INAPPLICABLE", "project:independent": "ACTIVE"} {
		if baseline[key] != want {
			t.Errorf("want %s = %s: %s", key, want, report)
		}
	}
	task := write("task.yaml", "- id: style\n  text: task value\n")
	override := parse(run("prefs", "explain", "--language", "go", "--task", "bugfix", "--task-file", task))
	if override["task:style"] != "ACTIVE" || override["user:style"] != "INAPPLICABLE" || override["project:style"] != "INAPPLICABLE" {
		t.Fatalf("task override not applied: %v", override)
	}
	if fresh := run("prefs", "explain", "--language", "go", "--task", "bugfix"); fresh != report {
		t.Errorf("ephemeral override changed durable preferences: %s", fresh)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readRequest(t, r)
		selectedTask := strings.Contains(body, "explicit-preference-task")
		if !strings.Contains(body, "independent value") || strings.Contains(body, "longer check") || strings.Contains(body, "task value") != selectedTask || strings.Contains(body, "user value") || strings.Contains(body, "project value") {
			t.Errorf("unexpected advisory prompt: %s", body)
		}
		answer(w, "done", nil)
	}))
	defer srv.Close()
	for _, args := range [][]string{
		{"run", "--pref-language", "go", "--pref-task", "bugfix", "hello"},
		{"run", "--pref-language", "go", "--pref-task", "bugfix", "--pref-task-file", task, "explicit-preference-task"},
	} {
		if data, err := c.cmd(srv.URL, args...).CombinedOutput(); err != nil {
			t.Fatalf("scripted run: %v: %s", err, data)
		}
	}
}
