package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"thrasymedes/internal/app"
	"thrasymedes/internal/session"
)

func handoffCommand(args []string, stdout, stderr io.Writer) int {
	incorrect := func() int { fmt.Fprintln(stderr, usage); return 2 }
	var err error
	switch {
	case len(args) == 2 && args[0] == "show":
		var h session.Handoff
		h, _, err = session.ReadHandoff(args[1], nil)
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
			if len(checks) >= session.HandoffCheckLimit {
				return fmt.Errorf("too many check references")
			}
			checks = append(checks, id)
			return nil
		})
		if flags.Parse(args[1:]) != nil || flags.NArg() != 1 || flags.Arg(0) == "" {
			return incorrect()
		}
		var id string
		id, err = app.SaveHandoff(flags.Arg(0), *decisions, *next, checks, os.Getenv("OPENAI_API_KEY"))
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
