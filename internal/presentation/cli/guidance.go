package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"

	"thrasymedes/internal/app"
)

const m5GuidanceUsage = `Usage: thras resources explain
       thras resources skill NAME [REFERENCE]
       thras prefs explain [--language LANGUAGE] [--task KIND] [--path PATH] [--task-file FILE]
       thras prefs explain --session ID
       thras prefs edit user|project FILE`

func guidanceCommand(command string, args []string, stdout, stderr io.Writer, dependencies app.ResourceDependencies) int {
	usage := func() int { fmt.Fprintln(stderr, m5GuidanceUsage); return 2 }
	fail := func(err error) int { fmt.Fprintln(stderr, terminalText(err.Error())); return 1 }
	if len(args) == 0 {
		return usage()
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(stdout, m5GuidanceUsage)
		return 0
	}
	var filters app.PreferenceFilters
	var sessionID string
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
		flags.StringVar(&filters.Language, "language", "", "language scope")
		flags.StringVar(&filters.Task, "task", "", "task kind scope")
		flags.StringVar(&filters.Path, "path", "", "workspace-relative path scope")
		flags.StringVar(&filters.TaskFile, "task-file", "", "ephemeral task preferences")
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
		report, err := app.ExplainResources(dependencies, "")
		if err != nil {
			return fail(err)
		}
		return encode(report)
	case "resources skill":
		reference := ""
		if len(args) == 3 {
			reference = args[2]
		}
		body, err := app.ReadSkill(dependencies, "", args[1], reference)
		if err != nil {
			return fail(err)
		}
		if _, err := io.WriteString(stdout, terminalText(body)); err != nil {
			return fail(err)
		}
	case "prefs edit":
		if err := app.EditPreferences(dependencies, "", args[1], args[2]); err != nil {
			return fail(err)
		}
		if _, err := fmt.Fprintln(stdout, "Saved", args[1], "preferences."); err != nil {
			return fail(err)
		}
	case "prefs explain":
		if sessionID != "" {
			report, err := app.ExplainSessionPreferences(dependencies, "", sessionID)
			if err != nil {
				return fail(err)
			}
			return encode(report)
		}
		snapshot, err := app.ExplainPreferences(dependencies, "", filters)
		if err != nil {
			return fail(err)
		}
		return encode(snapshot)
	}
	return 0
}
