package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"thrasymedes/internal/app"
	"thrasymedes/internal/guidance"
)

const m5GuidanceUsage = `Usage: thras resources explain
       thras resources skill NAME [REFERENCE]
       thras prefs explain [--language LANGUAGE] [--task KIND] [--path PATH] [--task-file FILE]
       thras prefs explain --session ID
       thras prefs edit user|project FILE`

func m5GuidanceCommand(command string, args []string, stdout, stderr io.Writer) int {
	usage := func() int { fmt.Fprintln(stderr, m5GuidanceUsage); return 2 }
	fail := func(err error) int { fmt.Fprintln(stderr, terminalText(err.Error())); return 1 }
	if len(args) == 0 {
		return usage()
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(stdout, m5GuidanceUsage)
		return 0
	}
	var context guidance.PreferenceContext
	var taskFile, sessionID string
	switch command + " " + args[0] {
	case "resources explain":
		if len(args) != 1 {
			return usage()
		}
	case "resources skill":
		if len(args) < 2 || len(args) > 3 || (len(args) == 3 && args[2] == "") {
			return usage()
		}
	case "prefs edit":
		if len(args) != 3 || (args[1] != "user" && args[1] != "project") {
			return usage()
		}
	case "prefs explain":
		flags := flag.NewFlagSet("prefs explain", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		flags.StringVar(&context.Language, "language", "", "language scope")
		flags.StringVar(&context.Task, "task", "", "task kind scope")
		flags.StringVar(&context.Path, "path", "", "workspace-relative path scope")
		flags.StringVar(&taskFile, "task-file", "", "ephemeral task preferences")
		flags.StringVar(&sessionID, "session", "", "read the latest recorded preference evaluation")
		if flags.Parse(args[1:]) != nil || flags.NArg() != 0 {
			return usage()
		}
		historical := false
		flags.Visit(func(f *flag.Flag) { historical = historical || f.Name == "session" })
		if historical && (sessionID == "" || flags.NFlag() != 1) {
			return usage()
		}
	default:
		return usage()
	}
	workspace, err := guidance.Workspace("")
	if err != nil {
		return fail(err)
	}
	context.Workspace = workspace
	encode := func(value any) int {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(value); err != nil {
			return fail(err)
		}
		return 0
	}
	switch command + " " + args[0] {
	case "resources explain":
		instructions, err := guidance.LoadInstructions(workspace)
		if err != nil {
			return fail(err)
		}
		skills, err := guidance.DiscoverSkills(workspace)
		if err != nil {
			return fail(err)
		}
		return encode(struct {
			Workspace    string                `json:"workspace"`
			Instructions guidance.Instructions `json:"instructions"`
			Skills       guidance.Skills       `json:"skills"`
		}{workspace, instructions, skills})
	case "resources skill":
		reference := ""
		if len(args) == 3 {
			reference = args[2]
		}
		body, err := guidance.ReadSkill(workspace, args[1], reference)
		if err != nil {
			return fail(err)
		}
		if _, err := io.WriteString(stdout, terminalText(body)); err != nil {
			return fail(err)
		}
	case "prefs edit":
		if err := guidance.EditPreferences(workspace, args[1], args[2]); err != nil {
			return fail(err)
		}
		if _, err := fmt.Fprintln(stdout, "Saved", args[1], "preferences."); err != nil {
			return fail(err)
		}
	case "prefs explain":
		if sessionID != "" {
			report, err := app.ExplainSessionPreferences(workspace, sessionID)
			if err != nil {
				return fail(err)
			}
			return encode(report)
		}
		prefs, err := guidance.LoadPreferences(workspace)
		if err != nil {
			return fail(err)
		}
		if taskFile != "" {
			task, err := guidance.LoadTaskPreferences(taskFile)
			if err != nil {
				return fail(err)
			}
			prefs = append(prefs, task...)
		}
		snapshot := guidance.ResolvePreferences(prefs, context)
		_, _, snapshot.Decisions = snapshot.Compile(func(text string) string { return text })
		return encode(snapshot)
	}
	return 0
}
