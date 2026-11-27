package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"thrasymedes/internal/app"
	core "thrasymedes/internal/usecase/session"
)

func handoffCommand(args []string, stdout, stderr io.Writer, dependencies core.Dependencies, inspection core.InspectionDependencies) int {
	incorrect := func() int { fmt.Fprintln(stderr, usage); return 2 }
	var err error
	switch {
	case len(args) == 2 && args[0] == "show":
		var h app.Handoff
		h, err = app.ShowHandoff(inspection, args[1])
		if err == nil {
			encoder := json.NewEncoder(stdout)
			encoder.SetIndent("", "  ")
			err = encoder.Encode(h)
		}
	case len(args) > 0 && args[0] == "save":
		flags := flag.NewFlagSet("handoff save", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		decisions := flags.String("decisions", "", "developer's decisions")
		next := flags.String("next", "", "developer's next work")
		var checks []string
		flags.Func("check", "recorded project check run ID; repeat to add more", func(id string) error {
			if len(checks) >= app.HandoffCheckLimit {
				return fmt.Errorf("too many check references")
			}
			checks = append(checks, id)
			return nil
		})
		if flags.Parse(args[1:]) != nil || flags.NArg() != 1 || flags.Arg(0) == "" {
			return incorrect()
		}
		var id string
		id, err = app.SaveHandoff(dependencies, flags.Arg(0), *decisions, *next, checks, os.Getenv("OPENAI_API_KEY"))
		if err == nil {
			_, err = fmt.Fprintln(stdout, id)
		}
	default:
		return incorrect()
	}
	if err != nil {
		fmt.Fprintln(stderr, terminalText(err.Error()))
		return 1
	}
	return 0
}
